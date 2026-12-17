# 图标原稿

`apple-touch-icon.svg` 是 iOS 主屏幕和 Safari 收藏用的图标原稿，`web/public/apple-touch-icon.png` 由它生成：
先按 1024×1024 渲染，再缩成 512×512 的不透明 PNG（iOS 会自己缩小并加圆角，给大图才不会发糊）。

```sh
# 用无头 Edge 或 Chrome 渲染（页面里只放一张 1024×1024 的 <img src="apple-touch-icon.svg">）
msedge --headless=new --hide-scrollbars --allow-file-access-from-files --window-size=1024,1024 --screenshot=icon1024.png icon.html
# 缩到 512×512、去掉透明通道
python -c "from PIL import Image; Image.open('icon1024.png').convert('RGB').resize((512,512), Image.LANCZOS).save('web/public/apple-touch-icon.png', optimize=True)"
```

改图形时注意：四角会被 iOS 裁成圆角，主体要留在中间约 80% 的范围里。
