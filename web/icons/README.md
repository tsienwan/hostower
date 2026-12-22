# 图标原稿

`apple-touch-icon.svg` 是 iOS 主屏幕和 Safari 收藏用的图标原稿，这些文件都由它生成：

- `web/public/touch-icon-512.png`：页面里声明的主屏幕图标；`web/public/apple-touch-icon.png` 内容一样，是没读到声明时 Safari 去根目录找的兜底。
- `web/public/favicon-32.png`、`favicon-192.png`、`favicon.ico`：给不认 SVG 的浏览器用的网站图标。

`push-badge.svg` 是安卓通知栏里小图标的原稿（单色剪影），渲染成 96×96、透明底的 `web/public/push-badge.png`。

`web/public/favicon.svg` 是另一份手写的矢量图标（没有底板、跟着深浅模式变色），图形和原稿一致。

生成方法：
先按 1024×1024 渲染，再缩成 512×512 的不透明 PNG（iOS 会自己缩小并加圆角，给大图才不会发糊）。

```sh
# 用无头 Edge 或 Chrome 渲染（页面里只放一张 1024×1024 的 <img src="apple-touch-icon.svg">）
msedge --headless=new --hide-scrollbars --allow-file-access-from-files --window-size=1024,1024 --screenshot=icon1024.png icon.html
# 缩到 512×512、去掉透明通道
python -c "from PIL import Image; Image.open('icon1024.png').convert('RGB').resize((512,512), Image.LANCZOS).save('web/public/touch-icon-512.png', optimize=True)"
cp web/public/touch-icon-512.png web/public/apple-touch-icon.png
# 不认 SVG 的浏览器（iOS 18 及更早的 Safari）用的网站图标：同一张图裁成圆角、透明底
python -c "
from PIL import Image, ImageDraw
im = Image.open('icon1024.png').convert('RGBA')
m = Image.new('L', im.size, 0); ImageDraw.Draw(m).rounded_rectangle((0, 0, 1023, 1023), radius=225, fill=255); im.putalpha(m)
im.resize((32, 32), Image.LANCZOS).save('web/public/favicon-32.png', optimize=True)
im.resize((192, 192), Image.LANCZOS).save('web/public/favicon-192.png', optimize=True)
im.resize((256, 256), Image.LANCZOS).save('web/public/favicon.ico', sizes=[(16, 16), (32, 32), (48, 48)])
"
```

改图形时注意：

- 四角会被 iOS 裁成圆角，主体要留在中间约 80% 的范围里。
- Safari 按图标的地址缓存，清网站数据也不一定刷新。图标改了，就把 `touch-icon-512.png` 换个文件名（比如加上序号），同步改 `web/index.html` 里的声明。
