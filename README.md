# Jutland

[English](./README_EN.md)

怒海激战（Jutland）是一款 2D 海战即时策略类游戏，基于 golang 游戏引擎 ebiten 实现。

> 目前该项目处于不定期更新状态，待完成度较高后会有 Release，抢先体验需要自备 Golang 开发环境~

## 如何开始

### 推荐设备

目前画面兼容仅完成 16" / 27" 屏幕的测试，推荐使用这两尺寸的屏幕进行体验 :)

CPU / 显卡要求木有很高，但过低估计会卡帧（因为目前有些优化做得不太好 orz）

### 游戏指南

任务选择页提供「经典 / 教学 / 测试」三个分类；第一次玩建议先进入「教学」，跟着屏幕上的键位提示完成基础操作、编队、潜艇、航空侦察、增援和火力打击练习。教学设计与配置说明见 [docs/tutorial/README.md](docs/tutorial/README.md)。

### Hacker

电脑实力太强怎么办？

1. <kbd>Ctrl</kbd> + <kbd>Shift</kbd> + <kbd>\`</kbd> 进入 Terminal
2. `help` 查看秘籍，输入 & <kbd>Enter</kbd> 教 TA 做人

是的，这个游戏内置外挂 :D

## 特别说明

本项目仅供学习，不得用于任何商业用途！

地图素材来自单机游戏《偷袭珍珠港》（2008）

声音素材来自单机游戏《钢铁的咆哮3》（2004）

战舰图片素材来自 [Tzoli](https://www.deviantart.com/tzoli/gallery)，[midnike](https://www.deviantart.com/midnike/gallery)，[shipbucket](https://www.deviantart.com/shipbucket/gallery)，[pinterest](https://jp.pinterest.com/FCZ_NN/pins/)，[bilibili](https://space.bilibili.com/650338906) 等

机场图标来自 [Flaticon](https://www.flaticon.com/free-icon/airport_1259687)（Flaticon 免费图标，按其授权要求注明来源）

以上素材中如有侵权烦请联系我删除，万分感谢！

## 开发指南

### 依赖环境

- make
- go 1.25 (CGO required)

### 启动命令

```shell
make build && ./jutland
```

### 仿真与平衡评估

仓库自带一套不启动游戏窗口的仿真/平衡评估工具（F0 纯公式 → F3 AI vs AI 完整任务），
可以跑可复现实验并产出 HTML / AI 报告、趋势与回归门禁。功能说明与命令见
[仿真与平衡评估指南](docs/simulation/README.md)。

## 参考资料

- [Ebiten Engine](https://ebitengine.org/)
