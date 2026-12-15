# Icon

`icon.svg` is the icon of tomleditor, and `icon.png` is it rendered at
1024×1024. The PNG files in `cmd/tomleditor/icons` are made from
`icon.png`:

```sh
for s in 16 32 48 256; do sips -z $s $s assets/icon.png --out cmd/tomleditor/icons/$s.png; done
```

The brackets and the T come from the [TOML logo](https://github.com/toml-lang/toml/tree/main/logos),
under the MIT License: see [LICENSE-TOML-logo.txt](LICENSE-TOML-logo.txt). Every release
archive, and the macOS app (`Contents/Resources`), includes that file.
