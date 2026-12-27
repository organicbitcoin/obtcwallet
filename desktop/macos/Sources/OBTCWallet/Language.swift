import Foundation

enum Language: String, CaseIterable {
    case chinese = "zh-Hans"
    case english = "en"

    func callAsFunction(_ chinese: String, _ english: String) -> String {
        self == .chinese ? chinese : english
    }

    var locale: Locale { Locale(identifier: rawValue) }

    func message(_ code: String) -> String {
        switch code {
        case "engineMissing": return self("找不到钱包组件。请重新构建完整应用。", "Wallet helper missing. Rebuild the app bundle.")
        case "engineLost", "closed": return self("钱包进程已断开。请重新打开钱包并检查交易记录。", "Connection lost. Reopen the wallet and check its activity.")
        case "storage": return self("无法访问钱包目录。请检查文件权限和可用空间。", "Check the wallet folder permissions and available space.")
        case "openFailed": return self("无法打开钱包。请确认没有其他进程正在使用它。", "Could not open the wallet. Check if another process is using it.")
        case "createFailed": return self("无法创建钱包。请检查种子和可用空间。", "Could not create the wallet. Check the seed and available space.")
        case "exists": return self("此处已有测试网钱包，现有数据已保留。", "A testnet wallet already exists. Its data is unchanged.")
        case "missingWallet": return self("未找到测试网钱包。", "No testnet wallet found.")
        case "seed": return self("请输入 32 至 128 位十六进制种子，长度须为偶数。", "Enter an even number of hexadecimal characters, from 32 to 128.")
        case "password": return self("密码至少需要 10 个字符，最长为 1024 字节。", "Use at least 10 characters and at most 1,024 bytes.")
        case "wrongPassword": return self("钱包密码不正确。", "Incorrect wallet password.")
        case "mismatch": return self("两次输入的密码不一致。", "The passwords don’t match.")
        case "verification": return self("备份校验不匹配。请核对组号和内容。", "Check the group numbers and characters against your backup.")
        case "random": return self("系统无法生成随机种子，请重试。", "Could not generate a secure random seed. Try again.")
        case "nodeFailed": return self("本机节点启动或连接失败。请检查磁盘空间后重新连接。", "Could not reach the bundled node. Check free disk space and reconnect.")
        case "fundingFailed": return self("本地测试链初始化失败，请重试。", "Could not fund the local test chain. Try again.")
        case "invalidPeer": return self("请输入 IP 和 P2P 端口，例如 127.0.0.1:19527。", "Enter an IP and P2P port, such as 127.0.0.1:19527.")
        case "notReady": return self("请等钱包与节点同步后再试。", "Wait for the wallet and node to synchronize.")
        case "addressFailed": return self("生成收款地址失败。请检查节点状态后重试。", "Unable to get an address. Check the node status and try again.")
        case "address": return self("地址无效或与当前网络不匹配。", "Invalid address or wrong network.")
        case "amount": return self("请输入大于零的金额，最多 8 位小数，使用小数点。", "Use a positive amount with a decimal point and up to 8 decimal places.")
        case "insufficient": return self("可用余额不足以支付金额及手续费。", "The available balance does not cover the amount and fee.")
        case "dust": return self("金额过小，无法满足网络的最小输出要求。", "The resulting output is too small to relay.")
        case "selection": return self("所选输出已不可用，或超过 100 笔。请刷新后重新选择。", "Inputs are unavailable or more than 100 were selected. Refresh your selection.")
        case "stale": return self("预览已超时或链状态有变。请重新核对交易。", "The review expired or the chain changed. Prepare a new transaction.")
        case "signFailed": return self("签名失败。请检查所选资金及网络状态。", "Signing failed. Check your funds and network status.")
        case "lockFailed": return self("无法确认私钥已锁定。请立即关闭钱包。", "Could not verify key locking. Close the wallet immediately.")
        case "broadcastUnknown": return self("广播结果未知。请先核对交易 ID 和交易记录，避免重复发送。", "Broadcast outcome unknown. Check the transaction ID and activity before sending again.")
        default: return self("钱包操作未完成，请刷新后重试。", "Wallet operation incomplete. Refresh and try again.")
        }
    }

    func status(_ n: Network) -> String {
        if !n.running { return self("离线", "Offline") }
        if !n.connected { return self("节点断开", "Node offline") }
        if n.ready { return self("已同步", "Synced") }
        if n.peers == 0 && !n.current { return self("等待对等节点", "Waiting for peers") }
        return self("同步中", "Syncing")
    }

    func kind(_ kind: String) -> String {
        switch kind {
        case "reward": return self("区块奖励", "Block reward")
        case "send": return self("转出", "Sent")
        case "renew": return self("资金续期", "Renewal")
        case "self": return self("转给自己", "Self-transfer")
        case "reap": return self("到期回收", "REAP")
        default: return self("收款", "Received")
        }
    }

    func risk(_ risk: String) -> String {
        switch risk {
        case "near_expiry": return self("临近到期", "Due soon")
        case "expiring": return self("即将到期", "Expiring")
        case "expired": return self("已到期", "Expired")
        case "too_late_next_block": return self("已过续期期限", "Too late")
        case "locked": return self("已锁定", "Locked")
        case "immature": return self("尚未成熟", "Immature")
        default: return self("正常", "Active")
        }
    }
}
