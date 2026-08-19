# Bamboo Image Skill

公司内部 Bamboo Canvas 图片生成与编辑 Skill，以 Codex Plugin Marketplace 形式分发。

## 支持环境

- macOS：Apple Silicon、Intel
- Windows：ARM64、AMD64
- 不需要安装 Go、Python 或 Node.js
- 暂不支持 Linux

## 安装

确保电脑能够访问公司 GitLab，并已配置 GitLab HTTPS 凭据。执行：

```bash
codex plugin marketplace add \
  https://gitlab.zhuziplay.com/skill/bambooskill.git \
  --ref main

codex plugin add bamboo-image@bamboo-internal
```

如果公司 GitLab 使用 SSH 认证，也可以执行：

```bash
codex plugin marketplace add \
  git@gitlab.zhuziplay.com:skill/bambooskill.git \
  --ref main

codex plugin add bamboo-image@bamboo-internal
```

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
3. 在 Codex 中发送：`使用 $bamboo-image 配置 API Key`。
4. 按提示配置。API Key 只保存在当前用户电脑的私有配置中，不会写入本仓库。

## 使用示例

```text
使用 $bamboo-image 使用 gpt-image-2 生成一张 16:9 的上海雨夜电影海报，霓虹灯光，电影感
```

```text
使用 $bamboo-image 使用 Nanobanana 2 生成一张 2K、1:1 的竹林熊猫插画
```

```text
使用 $bamboo-image 使用 Nano Banana 2 Lite 生成一张 16:9 的产品概念图
```

```text
使用 $bamboo-image 使用 Nanobanana Pro 生成一张 4K、16:9 的电影概念海报
```

```text
使用 $bamboo-image，把这张参考图改成水彩风格，保持人物姿势和构图不变
```

```text
使用 $bamboo-image，删除这张商品图片的背景，输出透明背景 PNG
```

## 更新

```bash
codex plugin marketplace upgrade bamboo-internal
codex plugin add bamboo-image@bamboo-internal
```

更新后重新打开 Codex，并新建一个任务。

## 仓库结构

```text
.agents/plugins/marketplace.json
plugins/bamboo-image/.codex-plugin/plugin.json
plugins/bamboo-image/skills/bamboo-image/
```

`plugins/bamboo-image/skills/bamboo-image/scripts/src` 是 CLI 源码。修改源码后必须重新构建四个平台二进制、运行 Go 测试并重新校验 Skill。
