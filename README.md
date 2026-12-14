# NJU Heartbeat for Windows

南京大学校园网自动登录工具。单个 EXE 常驻 Windows 系统托盘，定期检测网络，遇到校园网认证页时自动登录。支持 Windows 10/11 x64，无需管理员权限。

## 快速开始

1. 把 `nju-heartbeat.exe` 放到固定目录，双击运行。程序直接进入托盘，不弹出终端。
2. 右键点击通知区域的紫色信号猫，选择「账号设置」，输入学号和统一认证密码。保存后立即检测。
3. 如需登录 Windows 后自动运行，勾选「开机自启」。移动 EXE 后请重新勾选。

## 托盘状态

| 图标 | 状态 |
|---|---|
| <img src="assets/svg/heartbeat.svg" width="24" alt="紫色"> | 尚未配置账号 |
| <img src="assets/svg/online.svg" width="24" alt="绿色"> | 网络正常，悬停查看延迟 |
| <img src="assets/svg/connecting.svg" width="24" alt="黄色"> | 正在检测、登录或等待网络恢复 |
| <img src="assets/svg/error.svg" width="24" alt="红色"> | 网络或认证异常，请查看运行日志 |
| <img src="assets/svg/paused.svg" width="24" alt="灰色"> | 监控已暂停 |

默认每 120 秒检测一次。托盘菜单可以调整间隔、立即检测、暂停监控或查看实时日志。详见[重连测试、指标说明与本地数据](docs/monitoring.md)。

## 构建

需要 Go 1.25 或更高版本。在项目根目录运行以下命令，生成 `dist/nju-heartbeat.exe`。

```bash
./build.sh
```

源码位于 [cmd/nju-heartbeat](cmd/nju-heartbeat)，图标与资源定义位于 [assets](assets)。[更新 Windows 资源](assets/README.md)时才需要 LLVM。

## 致谢与许可

基于 [m0okra/nju-heartbeat](https://github.com/m0okra/nju-heartbeat) 开发，感谢原作者 Mystery Okra。

[MIT 许可证](LICENSE) · [Go 及 x/sys 许可](LICENSE-Go)
