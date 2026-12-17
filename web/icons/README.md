# 图标原稿

`apple-touch-icon.svg` 是 iOS 主屏幕和 Safari 收藏用的图标原稿，`web/public/touch-icon-512.png`（页面里声明的）和 `web/public/apple-touch-icon.png`（没声明时 Safari 去根目录找的兜底）由它生成，两个文件内容一样：
先按 1024×1024 渲染，再缩成 512×512 的不透明 PNG（iOS 会自己缩小并加圆角，给大图才不会发糊）。

```sh
# 用无头 Edge 或 Chrome 渲染（页面里只放一张 1024×1024 的 <img src="apple-touch-icon.svg">）
msedge --headless=new --hide-scrollbars --allow-file-access-from-files --window-size=1024,1024 --screenshot=icon1024.png icon.html
# 缩到 512×512、去掉透明通道
python -c "from PIL import Image; Image.open('icon1024.png').convert('RGB').resize((512,512), Image.LANCZOS).save('web/public/touch-icon-512.png', optimize=True)"
cp web/public/touch-icon-512.png web/public/apple-touch-icon.png
```

改图形时注意：

- 四角会被 iOS 裁成圆角，主体要留在中间约 80% 的范围里。
- Safari 按图标的地址缓存，清网站数据也不一定刷新。图标改了，就把 `touch-icon-512.png` 换个文件名（比如加上序号），同步改 `web/index.html` 里的声明。
