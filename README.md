# Bamboo Canvas Skills

公司内部 Bamboo Canvas Skill，以 Codex Plugin Marketplace 形式分发。当前包含：

- `$bamboo-image`：图片生成与编辑
- `$bamboo-audio`：语音、音乐和音效生成

两个插件互相独立，可以只安装其中一个。API Key 写入同一份本机 Bamboo Canvas 配置，配过一次即可共用。

## 支持环境

- macOS：Apple Silicon、Intel
- Windows：ARM64、AMD64
- Linux：ARM64、AMD64
- 不需要安装 Go、Python 或 Node.js

## 安装

确保电脑能够访问公司 GitLab，并已配置 GitLab HTTPS 凭据。执行：

```bash
codex plugin marketplace add \
  https://gitlab.zhuziplay.com/skill/bambooskill.git \
  --ref main

codex plugin add bamboo-image@bamboo-internal
codex plugin add bamboo-audio@bamboo-internal
```

如果公司 GitLab 使用 SSH 认证，也可以执行：

```bash
codex plugin marketplace add \
  git@gitlab.zhuziplay.com:skill/bambooskill.git \
  --ref main

codex plugin add bamboo-image@bamboo-internal
codex plugin add bamboo-audio@bamboo-internal
```

只需要音频时，只执行 `codex plugin add bamboo-audio@bamboo-internal` 即可，不必先安装图片插件。

安装后重新打开 Codex，并新建一个任务。

### 从旧市场名称迁移

如果之前安装过 `zhuziplay-internal`，先移除旧插件和市场，再按上面的安装命令重新添加：

```bash
codex plugin remove bamboo-image@zhuziplay-internal
codex plugin marketplace remove zhuziplay-internal
```

## 配置 API Key

1. 登录 Bamboo Canvas，进入“开发者设置 → API Keys”。
2. 创建一个 API Key。
3. 在 Codex 中发送：`使用 $bamboo-audio 配置 API Key` 或 `使用 $bamboo-image 配置 API Key`。
4. 按提示配置。API Key 只保存在当前用户电脑的私有配置中，不会写入本仓库。

## 使用示例

```text
使用 $bamboo-image 使用 gpt-image-2 生成一张 16:9 的上海雨夜电影海报，霓虹灯光，电影感
```

```text
使用 $bamboo-image 使用 Nanobanana 2 把这张图片改成水彩风格，保持人物姿势和构图不变
```

```text
使用 $bamboo-audio 用 jack_cheng 朗读：欢迎来到上海
```

```text
使用 $bamboo-audio 生成一首关于离开故乡的抒情歌曲
```

```text
使用 $bamboo-audio 生成一段 8 秒的上海雨夜街头环境声
```

## 更新

```bash
codex plugin marketplace upgrade bamboo-internal
codex plugin add bamboo-image@bamboo-internal
codex plugin add bamboo-audio@bamboo-internal
```

更新后重新打开 Codex，并新建一个任务。

## 仓库结构

```text
.agents/plugins/marketplace.json
plugins/bamboo-image/.codex-plugin/plugin.json
plugins/bamboo-image/skills/bamboo-image/
plugins/bamboo-audio/.codex-plugin/plugin.json
plugins/bamboo-audio/skills/bamboo-audio/
```

CLI 源码分别在各 Skill 的 `scripts/src`。修改源码后必须重新构建六个平台/架构二进制、运行 Go 测试并重新校验 Skill。
