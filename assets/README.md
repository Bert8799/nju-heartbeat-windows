# Windows 资源

`svg/` 保存图标原稿，`ico/` 保存多尺寸图标。`heartbeat.rc` 将图标和许可文本打包进 EXE。资源 101 用于应用和未配置状态，102 至 105 分别用于在线、重连、异常和暂停。

修改 SVG 后，先导出对应的 ICO，再从项目根目录运行以下命令更新资源。

```bash
llvm-rc /no-preprocess /FO assets/heartbeat.res assets/heartbeat.rc
llvm-cvtres /machine:x64 /timestamp:0 /out:cmd/nju-heartbeat/heartbeat_windows_amd64.syso assets/heartbeat.res
./build.sh
```
