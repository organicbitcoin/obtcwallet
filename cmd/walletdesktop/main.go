// walletdesktop is the private child process of OBTC Wallet. It never
// listens for wallet RPC. Only the parent owns the other ends of its pipes.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

type request struct {
	Action     string   `json:"action"`
	Wallet     uint32   `json:"wallet,omitempty"`
	Passphrase string   `json:"passphrase,omitempty"`
	Seed       string   `json:"seed,omitempty"`
	Address    string   `json:"address,omitempty"`
	Amount     int64    `json:"amount,omitempty"`
	Outpoints  []string `json:"outpoints,omitempty"`
	Ticket     string   `json:"ticket,omitempty"`
	Fresh      bool     `json:"fresh,omitempty"`
	Peer       string   `json:"peer,omitempty"`
}

type response struct {
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

// Only these stable codes cross the pipe. Never echo requests or underlying
// error messages, which may contain local paths or wallet data.
type fault string

func (f fault) Error() string { return string(f) }

func (s *service) reply(line []byte) response {
	var req request
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		return response{Error: "invalidRequest"}
	}
	data, err := s.handle(req)
	if err != nil {
		var code fault
		if errors.As(err, &code) {
			return response{Error: string(code)}
		}
		return response{Error: "walletError"}
	}
	return response{Data: data}
}

func (s *service) handle(r request) (any, error) {
	switch r.Action {
	case "welcome":
		return s.welcome()
	case "close":
		if err := s.close(); err != nil {
			return nil, err
		}
		return s.welcome()
	case "create", "restore", "open", "demo":
		if s.active != nil {
			return nil, fault("alreadyOpen")
		}
		if err := s.open(r); err != nil {
			return nil, err
		}
		state, err := s.active.snapshot()
		if err != nil {
			_ = s.close()
		}
		return state, err
	}

	a := s.active
	if a == nil {
		return nil, fault("closed")
	}
	switch r.Action {
	case "state":
		return a.snapshot()
	case "connect":
		if err := a.connect(s.executable, r.Peer); err != nil {
			return nil, err
		}
		return a.snapshot()
	case "disconnect":
		if a.demo() {
			return nil, fault("invalidRequest")
		}
		a.disconnect()
		return a.snapshot()
	case "receive":
		return a.receive(r.Fresh)
	case "sign":
		return a.sign(r)
	case "discard":
		a.pending = nil
		return true, nil
	case "broadcast":
		return a.broadcast(r.Ticket)
	case "mine":
		if !a.demo() || !a.status().Ready {
			return nil, fault("notReady")
		}
		if _, err := a.node.client.Generate(1); err != nil {
			return nil, fault("nodeFailed")
		}
		return true, nil
	default:
		return nil, fault("invalidRequest")
	}
}

// A single request at a time serializes address creation, transaction
// preparation, publication and teardown. EOF also closes an abandoned UI.
func (s *service) serve(in io.Reader, out io.Writer) {
	defer s.close()
	scanner := bufio.NewScanner(in)
	encoder := json.NewEncoder(out)
	for scanner.Scan() {
		line := scanner.Bytes()
		reply := s.reply(line)
		clear(line)
		if encoder.Encode(reply) != nil {
			return
		}
	}
}

func main() {
	// If the UI exits mid-reply, handle the write error in serve so its
	// deferred cleanup can unload the wallet and stop the bundled node.
	signal.Ignore(syscall.SIGPIPE)

	dir, err := os.UserConfigDir()
	if err != nil {
		os.Exit(1)
	}
	exe, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	s := service{
		root:       filepath.Join(dir, "OBTC Wallet"),
		executable: filepath.Join(filepath.Dir(exe), "obtcd"),
	}
	s.serve(os.Stdin, os.Stdout)
}
