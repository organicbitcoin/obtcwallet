import Foundation

struct EngineError: Error, Equatable {
    let code: String
    init(_ code: String) { self.code = code }
}

private struct Reply<Value: Decodable>: Decodable {
    let data: Value?
    let error: String?
}

// There is a single outstanding request. In particular there is no automatic
// replay after a broken pipe, even for an apparently failed publication.
actor Engine {
    private let executable: URL
    private let home: String
    private var child: Process?
    private var input: FileHandle?
    private var output: FileHandle?

    init(
        executable: URL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/wallet-engine"),
        home: String = NSHomeDirectory()
    ) {
        self.executable = executable
        self.home = home
    }

    private func start() throws {
        if let child {
            guard child.isRunning else {
                close()
                throw EngineError("engineLost")
            }
            return
        }
        let process = Process()
        let stdin = Pipe()
        let stdout = Pipe()
        process.executableURL = executable
        process.standardInput = stdin
        process.standardOutput = stdout
        process.standardError = FileHandle.nullDevice
        // Never pass user shell secrets, RPC configuration or proxy settings.
        process.environment = [
            "HOME": home,
            "TMPDIR": FileManager.default.temporaryDirectory.path
        ]
        do {
            try process.run()
        } catch {
            throw EngineError("engineMissing")
        }
        input = stdin.fileHandleForWriting
        output = stdout.fileHandleForReading
        child = process
    }

    func close() {
        // EOF asks the helper to unload its database and stop its own node.
        try? input?.close()
        try? output?.close()
        input = nil
        output = nil
        child = nil
    }

    func call<T: Decodable & Sendable>(_ request: Request, as type: T.Type = T.self) throws -> T {
        try start()
        guard let input, let output else { throw EngineError("engineLost") }
        var body = try JSONEncoder().encode(request)
        body.append(0x0a)
        defer { body.resetBytes(in: 0..<body.count) }
        guard body.count < 64 * 1024 else { throw EngineError("invalidRequest") }

        let reply: Reply<T>
        do {
            try input.write(contentsOf: body)
            var data = Data()
            repeat {
                // FileHandle.read(upToCount:) may wait for the full count
                // on a macOS pipe. Read only the bytes currently available.
                var fd = pollfd(fd: output.fileDescriptor, events: Int16(POLLIN), revents: 0)
                let ready = Darwin.poll(&fd, 1, 90_000)
                if ready < 0 && errno == EINTR { continue }
                guard ready > 0 else { throw EngineError("engineLost") }
                let part = output.availableData
                guard !part.isEmpty, data.count + part.count <= 16 * 1024 * 1024 else {
                    throw EngineError("engineLost")
                }
                data.append(part)
            } while data.last != 0x0a
            reply = try JSONDecoder().decode(Reply<T>.self, from: data)
        } catch {
            close()
            throw EngineError("engineLost")
        }
        if let code = reply.error { throw EngineError(code) }
        guard let result = reply.data else {
            close()
            throw EngineError("engineLost")
        }
        return result
    }
}
