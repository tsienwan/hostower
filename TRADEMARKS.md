# 商标说明

**简体中文** | [English](TRADEMARKS.en.md)

Hostower 的**代码**按 [GNU AGPL-3.0](LICENSE) 开源；**名称和图标**不在开源许可之内，是项目的商标。
这两件事是分开的：AGPL 给了你使用、修改、再发布代码的自由，但没有给你用“Hostower”这个名字和图标来代表你自己的版本的权利。

“Hostower”文字和 Hostower 图标是 Hostower 作者使用的商标（™，尚未注册）。

## 不需要许可就可以

- 原样使用、部署官方发布的 Hostower（包括在公司内部、为客户部署），并如实称它为 Hostower。
- 在文章、教程、评测、对比里提到 Hostower，配上指向官方仓库的链接。
- 说明你的项目“基于 Hostower”“兼容 Hostower”“Hostower 的插件或规则包”，只要不让人以为它是官方出品或得到了官方认可。
- 为了提交改进（拉取请求）而修改代码，在开发分支里继续叫 Hostower。

## 需要换名字和图标

- **再发布修改过的版本**：改过代码再分发（可执行文件、镜像、安装包）或者拿它对外提供服务时，请换一个不会和 Hostower 混淆的名字和图标，并去掉界面上的 Hostower 品牌。
  可以在说明里写“基于 Hostower”。
- **商业产品或服务**：不要在产品名、公司名、域名、应用商店名称里用 “Hostower” 或容易混淆的近似名称，也不要用 Hostower 图标或仿制图标。
- **不要冒充官方构建**：不要把不是用官方发布私钥签出来的构建称为“官方版”“正式版”，也不要伪造界面上的构建签名标识。

AGPL 的义务不会因为换了名字而消失：修改后的版本通过网络提供服务时，仍然要向用户提供对应的源代码。

## 怎么确认是官方构建

官方发布的可执行文件末尾带有构建封签，由发布私钥签出：

- 界面上“设置 → 关于 → 构建”显示“发布签名校验通过”，并给出发布公钥指纹；
- 也可以在主机上离线校验，不依赖文件里编译进去的任何东西：

  ```bash
  hostower verify <官方发布公钥> /usr/local/bin/hostower
  ```

只看界面上的标识是不够的：别人改了代码可以把标识一起伪造。**以公钥指纹为准**——它必须和下面公布的官方指纹完全一致。

官方发布公钥指纹：**`228B-FAB7-18CF-6945-AE2D-4539-30A8-14BF`**

官方发布公钥（离线校验时用）：

```
T/UQ4YvFU4tm8dfuwL63MjGtamOPWrI2bxgnblWRUXk=
```

指纹对不上的构建都不是官方构建。

## 第三方商标

应用市场里出现的其他软件和服务的名称、图标（例如 Redis、PostgreSQL、Claude Code、DeepSeek）属于各自的所有者，
在这里只用来标明是哪个应用，不表示它们的所有者认可或赞助本项目。图标的来源见 [internal/apps/catalog/icons/README.md](internal/apps/catalog/icons/README.md)，
“助手”页里的头像见 [web/src/assets/brands/README.md](web/src/assets/brands/README.md)。

如果对名称或图标的使用有疑问，请先开 issue 询问。
