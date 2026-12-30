# Changelog

## [0.4.3](https://github.com/tomczykhubert/porch/compare/v0.4.2...v0.4.3) (2026-12-30)


### Features

* **ui:** four columns up to the width of an ultrawide screen ([#321](https://github.com/tomczykhubert/porch/issues/321)) ([eb8eabf](https://github.com/tomczykhubert/porch/commit/eb8eabf97310649d42ebb3ed16663ac6e964ff47))
* **ui:** notifications are easier to read, in the card and in the full list ([#322](https://github.com/tomczykhubert/porch/issues/322)) ([ae4ffeb](https://github.com/tomczykhubert/porch/commit/ae4ffeb0b7e6b253c1be1d1d15802364510f2262))


### Bug fixes

* **ui:** the palette has a close button on a phone ([#320](https://github.com/tomczykhubert/porch/issues/320)) ([ddeddfa](https://github.com/tomczykhubert/porch/commit/ddeddfa59e90dc1e7e9ead16dbe7c30ed5840854))

## [0.4.2](https://github.com/tomczykhubert/porch/compare/v0.4.1...v0.4.2) (2026-12-24)


### Features

* ntfy notifications in a card beside the clock ([#309](https://github.com/tomczykhubert/porch/issues/309)) ([662a43a](https://github.com/tomczykhubert/porch/commit/662a43a27bf23d7d53330b29ea2899a640f523df))
* **ui:** a widget tile's name takes up to two lines ([#317](https://github.com/tomczykhubert/porch/issues/317)) ([e15d85f](https://github.com/tomczykhubert/porch/commit/e15d85f67b1734f298c1a0f073eb31f5f272993e))
* **ui:** draw Cyrillic, Greek and Vietnamese text in Inter ([#316](https://github.com/tomczykhubert/porch/issues/316)) ([6193d7a](https://github.com/tomczykhubert/porch/commit/6193d7a2d01f9e83da1ce6ab310bf0e55e3eeab2))
* **ui:** the full list of notifications, and hiding them in this browser ([#314](https://github.com/tomczykhubert/porch/issues/314)) ([9f3ff3c](https://github.com/tomczykhubert/porch/commit/9f3ff3cbb550199f4f7df7b54ff2541d6eba1152))


### Bug fixes

* **ui:** buttons in the notifications list and the preview are visible in the dark theme ([#319](https://github.com/tomczykhubert/porch/issues/319)) ([b242955](https://github.com/tomczykhubert/porch/commit/b242955d6cfe260ce540945d3f5b3d1497267ddd))

## [0.4.1](https://github.com/tomczykhubert/porch/compare/v0.4.0...v0.4.1) (2026-12-24)


### Features

* **widgets:** a form for reporting a widget that stopped working ([#310](https://github.com/tomczykhubert/porch/issues/310)) ([9e0fdc4](https://github.com/tomczykhubert/porch/commit/9e0fdc48766c3033bd256403a9c1a8d6f6540082))


### Bug fixes

* **ui:** every control has the same hover, corners and focus ring ([#307](https://github.com/tomczykhubert/porch/issues/307)) ([4b57019](https://github.com/tomczykhubert/porch/commit/4b570194e962d3870568bcc6c98ffd7f5b024000))

## [0.4.0](https://github.com/tomczykhubert/porch/compare/v0.3.2...v0.4.0) (2026-12-24)


### ⚠ BREAKING CHANGES

* **ui:** other_apps: true on a tab shows a dock of its hidden apps ([#298](https://github.com/tomczykhubert/porch/issues/298))

### Features

* **config:** keep a tile off the page with page: false, still found by search ([#285](https://github.com/tomczykhubert/porch/issues/285)) ([c0bb8e0](https://github.com/tomczykhubert/porch/commit/c0bb8e0fc057fa85da01391a4a6af7c65fde6b3f))
* **search:** browse every app from an empty palette, in sections by group ([#286](https://github.com/tomczykhubert/porch/issues/286)) ([c401de2](https://github.com/tomczykhubert/porch/commit/c401de2a645f5aba48f901676d9ce3f2a629eda9))
* **search:** figures and status of an app off the page in the preview ([#288](https://github.com/tomczykhubert/porch/issues/288)) ([9e21e49](https://github.com/tomczykhubert/porch/commit/9e21e49b9aaf30ccedd46af0e890fb439bf85d69))
* **search:** find a group's apps by typing its name ([#289](https://github.com/tomczykhubert/porch/issues/289)) ([af88047](https://github.com/tomczykhubert/porch/commit/af88047b20145119c63cd277d15fea67be5061dd))
* **search:** qualifiers in the palette instead of group chips ([#296](https://github.com/tomczykhubert/porch/issues/296)) ([1ea2e43](https://github.com/tomczykhubert/porch/commit/1ea2e43905618d127ba748387b104b5c49d92cea))
* **search:** the Other apps entry opens the palette on the apps kept off the page ([#292](https://github.com/tomczykhubert/porch/issues/292)) ([87342b7](https://github.com/tomczykhubert/porch/commit/87342b7cf75ade828af6b77030999e3cc1b22381))
* **search:** the rest of a widget's figures in the preview pane ([#290](https://github.com/tomczykhubert/porch/issues/290)) ([4aa8550](https://github.com/tomczykhubert/porch/commit/4aa85506a2b9a1458cc7a1a8ac978598c1d4e60b))
* **ui:** an Other apps entry in the grid for the apps off the page ([#287](https://github.com/tomczykhubert/porch/issues/287)) ([c1d396c](https://github.com/tomczykhubert/porch/commit/c1d396c99c56420297e8ead8b0fbfb6c479e7e8f))
* **ui:** five and six columns on wide screens ([#295](https://github.com/tomczykhubert/porch/issues/295)) ([3948ad8](https://github.com/tomczykhubert/porch/commit/3948ad8e3034897348b0cfccc3f75fe3a148f84c))
* **ui:** other_apps: true on a tab shows a dock of its hidden apps ([#298](https://github.com/tomczykhubert/porch/issues/298)) ([2283fd4](https://github.com/tomczykhubert/porch/commit/2283fd48408314a7df91fda08fcafa1ee1ad1a9d))
* **ui:** the Other apps button in the window's corner instead of the dock ([#300](https://github.com/tomczykhubert/porch/issues/300)) ([85b500e](https://github.com/tomczykhubert/porch/commit/85b500e3b18f52129194dc78fe2fcd2effa2da40))

## [0.3.2](https://github.com/tomczykhubert/porch/compare/v0.3.1...v0.3.2) (2026-12-20)


### Features

* **search:** a preview of the chosen result beside the palette's results ([#282](https://github.com/tomczykhubert/porch/issues/282)) ([d16311f](https://github.com/tomczykhubert/porch/commit/d16311f44d9da3281eb0f9aa7af40bdc3011978d))
* **ui:** a plain page background instead of the corner glow ([#280](https://github.com/tomczykhubert/porch/issues/280)) ([b961601](https://github.com/tomczykhubert/porch/commit/b961601306aa1ffd7ac9dcb1dc2c40de095fc23c))
* **ui:** a wallpaper behind the page, or the deployer's own image ([#283](https://github.com/tomczykhubert/porch/issues/283)) ([d770102](https://github.com/tomczykhubert/porch/commit/d7701024e504cadbb7e503040ce7c59cadf2de7f))

## [0.3.1](https://github.com/tomczykhubert/porch/compare/v0.3.0...v0.3.1) (2026-12-19)


### Features

* **search:** pasting on the page starts a search ([#272](https://github.com/tomczykhubert/porch/issues/272)) ([53edc3c](https://github.com/tomczykhubert/porch/commit/53edc3c3bc6600d51c4e2239f0680498b8128c34))
* **search:** tabs as results in the search palette ([#277](https://github.com/tomczykhubert/porch/issues/277)) ([523863c](https://github.com/tomczykhubert/porch/commit/523863ca647303cfcffb5cadb94dcbac9ca778be))
* **server:** a strict Content-Security-Policy on the page ([#275](https://github.com/tomczykhubert/porch/issues/275)) ([9c78980](https://github.com/tomczykhubert/porch/commit/9c78980aeb0b101b744568f9ae3445c57df90af3))


### Bug fixes

* **ui:** on iOS the glow fades out towards Safari's bars instead of ending in an edge ([#278](https://github.com/tomczykhubert/porch/issues/278)) ([49e6dcc](https://github.com/tomczykhubert/porch/commit/49e6dcc79b95d40c4365e538857859912c277ca4))
* **ui:** the top bar stays in view ([#274](https://github.com/tomczykhubert/porch/issues/274)) ([3e16164](https://github.com/tomczykhubert/porch/commit/3e16164e6a2726853240860bddb2daa1bfe5d0ee))
* **ui:** the top bar's strip no longer cuts the glow on a page that does not scroll ([#276](https://github.com/tomczykhubert/porch/issues/276)) ([65d0f19](https://github.com/tomczykhubert/porch/commit/65d0f190197eab35c471cfff0e6749533e6ee2e6))

## [0.3.0](https://github.com/tomczykhubert/porch/compare/v0.2.7...v0.3.0) (2026-12-19)


### ⚠ BREAKING CHANGES

* **config:** remove header links; move them to a group's links or to sites ([#210](https://github.com/tomczykhubert/porch/issues/210))

### Features

* **config:** remove header links; move them to a group's links or to sites ([#210](https://github.com/tomczykhubert/porch/issues/210)) ([508ff34](https://github.com/tomczykhubert/porch/commit/508ff34f5b77679710e52fe874a9d74446697a4a))


### Bug fixes

* **ui:** tabs that do not fit go into a "More" menu ([#217](https://github.com/tomczykhubert/porch/issues/217)) ([0cbe300](https://github.com/tomczykhubert/porch/commit/0cbe300f3795211ce7a815da4829fce66435915c))

## [0.2.7](https://github.com/tomczykhubert/porch/compare/v0.2.6...v0.2.7) (2026-12-19)


### Features

* **widgets:** Aurral ([#267](https://github.com/tomczykhubert/porch/issues/267)) ([05fddcf](https://github.com/tomczykhubert/porch/commit/05fddcf881f2d572ae52c07eff52c87ccbb2f57d))
* **widgets:** qBittorrent ([#264](https://github.com/tomczykhubert/porch/issues/264)) ([4760568](https://github.com/tomczykhubert/porch/commit/4760568e21948e1562800e465ff40bd121f09a16))
* **widgets:** Sure ([#266](https://github.com/tomczykhubert/porch/issues/266)) ([87d476b](https://github.com/tomczykhubert/porch/commit/87d476bfa32439c716195aa3f445cd1439fbf613))


### Bug fixes

* **ui:** figure labels line up in tiles with a bar ([#268](https://github.com/tomczykhubert/porch/issues/268)) ([f880fde](https://github.com/tomczykhubert/porch/commit/f880fdec343c8dc849f2e312ee9939cc26b9eeaf))

## [0.2.6](https://github.com/tomczykhubert/porch/compare/v0.2.5...v0.2.6) (2026-12-16)


### Features

* **config:** audiences of single users ([#245](https://github.com/tomczykhubert/porch/issues/245)) ([7dc68a1](https://github.com/tomczykhubert/porch/commit/7dc68a104aa862a42f5526257bdb3fb9ba704b22))
* **widgets:** Cleanuparr ([#247](https://github.com/tomczykhubert/porch/issues/247)) ([309c5cf](https://github.com/tomczykhubert/porch/commit/309c5cf7f412c65d7d2e0bae4f602a5e1e68e0aa))
* **widgets:** personal tiles and SparkyFitness ([#248](https://github.com/tomczykhubert/porch/issues/248)) ([520f0d5](https://github.com/tomczykhubert/porch/commit/520f0d5f92632014f1bc2d02bf1f1e7b102a7bdc))

## [0.2.5](https://github.com/tomczykhubert/porch/compare/v0.2.4...v0.2.5) (2026-12-15)


### Bug fixes

* **ui:** clearer warning when a figure passes its threshold ([#237](https://github.com/tomczykhubert/porch/issues/237)) ([0e4fcb1](https://github.com/tomczykhubert/porch/commit/0e4fcb11b0165987ff0ffc40891e4d143815bcac))

## [0.2.4](https://github.com/tomczykhubert/porch/compare/v0.2.3...v0.2.4) (2026-12-15)


### Features

* **widgets:** a Jellyfin widget ([#229](https://github.com/tomczykhubert/porch/issues/229)) ([b8e6096](https://github.com/tomczykhubert/porch/commit/b8e6096063afc6f93feea262e98c8074595275fb))

## [0.2.3](https://github.com/tomczykhubert/porch/compare/v0.2.2...v0.2.3) (2026-12-15)


### Features

* **search:** the Visit URL row shows a link glyph ([#216](https://github.com/tomczykhubert/porch/issues/216)) ([0f019a2](https://github.com/tomczykhubert/porch/commit/0f019a2c82b73fb746a976dd184b4a583bfa6124))
* **widgets:** a Backrest widget ([#226](https://github.com/tomczykhubert/porch/issues/226)) ([c8bd27c](https://github.com/tomczykhubert/porch/commit/c8bd27c63c5dab0a4253ce87245f6d9746d77a98))
* **widgets:** a Proxmox Backup Server widget ([#225](https://github.com/tomczykhubert/porch/issues/225)) ([021929e](https://github.com/tomczykhubert/porch/commit/021929e7c7e04b18ce7d72b5b8328824d75fcb04))
* **widgets:** an Alertmanager widget ([#218](https://github.com/tomczykhubert/porch/issues/218)) ([f4a7c4d](https://github.com/tomczykhubert/porch/commit/f4a7c4d232863070cd50a19535dc756cf1f83588))


### Bug fixes

* **icons:** only an icon's current address is cached for good ([#215](https://github.com/tomczykhubert/porch/issues/215)) ([6f6650d](https://github.com/tomczykhubert/porch/commit/6f6650d7999b2256d9b3745c49e23efb208c34bf))
* **ui:** the tab bar marks the right tab however the URL spells its name ([#222](https://github.com/tomczykhubert/porch/issues/222)) ([c2bb2a8](https://github.com/tomczykhubert/porch/commit/c2bb2a8e869e80af639c54e2373d4f07f1f417b3))

## [0.2.2](https://github.com/tomczykhubert/porch/compare/v0.2.1...v0.2.2) (2026-12-14)


### Features

* **config:** audiences for a widget, and entries a viewer must all be in ([#209](https://github.com/tomczykhubert/porch/issues/209)) ([ad3858b](https://github.com/tomczykhubert/porch/commit/ad3858b4fc41306c86542c52ca3633621343356c))


### Bug fixes

* **ui:** tabs that do not fit stay reachable ([#211](https://github.com/tomczykhubert/porch/issues/211)) ([d6edd54](https://github.com/tomczykhubert/porch/commit/d6edd548561471a58c276ba5fc2637278d69cb56))

## [0.2.1](https://github.com/tomczykhubert/porch/compare/v0.2.0...v0.2.1) (2026-12-14)


### Features

* **widgets:** a Bazarr widget ([#198](https://github.com/tomczykhubert/porch/issues/198)) ([a71cc30](https://github.com/tomczykhubert/porch/commit/a71cc30fc3976db978d47ca3d5ac6549d10a2dab))
* **widgets:** a Paperless-ngx widget ([#197](https://github.com/tomczykhubert/porch/issues/197)) ([48d6d24](https://github.com/tomczykhubert/porch/commit/48d6d244971c4ee3289edd88de81a86cf2ebb4c4))


### Bug fixes

* **ui:** tiles and their figures fit at every width ([#201](https://github.com/tomczykhubert/porch/issues/201)) ([c152d55](https://github.com/tomczykhubert/porch/commit/c152d556216d521deec2648419c72311ae33e906))

## [0.2.0](https://github.com/tomczykhubert/porch/compare/v0.1.0...v0.2.0) (2026-12-14)


### Features

* **widgets:** choose a widget's figures, and a Seerr widget ([#185](https://github.com/tomczykhubert/porch/issues/185)) ([cffff69](https://github.com/tomczykhubert/porch/commit/cffff69d1a2e93208e558311335993528298ee3e))
* **widgets:** Sonarr and Radarr widgets ([#191](https://github.com/tomczykhubert/porch/issues/191)) ([e7d59a2](https://github.com/tomczykhubert/porch/commit/e7d59a2ddc267bfef7ebef0adc8e9675b1920e06))


### Other changes

* **release:** the quick start and the examples use the 0.2 image ([#194](https://github.com/tomczykhubert/porch/issues/194)) ([3a0158e](https://github.com/tomczykhubert/porch/commit/3a0158ef94b4389da2d086aa650cb2cc144a764e))

## 0.1.0 (2026-12-13)


### Features

* **auth:** identify the viewer and show each audience only its items ([#68](https://github.com/tomczykhubert/porch/issues/68)) ([a3691d4](https://github.com/tomczykhubert/porch/commit/a3691d4beb05ab0b8b9c006e3c4a5ef854745d3c))
* **config:** icons per theme (a light and a dark file) ([#132](https://github.com/tomczykhubert/porch/issues/132)) ([26a9a96](https://github.com/tomczykhubert/porch/commit/26a9a960c6a367297c22cbbac43813a7011648bb))
* **config:** reload the config when its file changes ([#62](https://github.com/tomczykhubert/porch/issues/62)) ([13833a1](https://github.com/tomczykhubert/porch/commit/13833a1fbded0c1ff86d5294c7ea99d49cab5311))
* **config:** resolve secrets from env vars or files without ever printing them ([#61](https://github.com/tomczykhubert/porch/issues/61)) ([35a7e44](https://github.com/tomczykhubert/porch/commit/35a7e44319f1122fb3863bce53b7913b607739d8))
* **config:** YAML config with a JSON Schema and line-numbered validation errors ([#59](https://github.com/tomczykhubert/porch/issues/59)) ([1f969a0](https://github.com/tomczykhubert/porch/commit/1f969a08119b72c3d229dc579b2af6e538d65340))
* logo and favicon ([#118](https://github.com/tomczykhubert/porch/issues/118)) ([d42ea03](https://github.com/tomczykhubert/porch/commit/d42ea03c9bb6bb28497c57799d99e776c01af3d8))
* **search:** "Visit URL" row for a typed address ([#84](https://github.com/tomczykhubert/porch/issues/84)) ([a329620](https://github.com/tomczykhubert/porch/commit/a32962079d7521ae7bd12d6e042304c0d041629f))
* **search:** configurable web search engine ([#83](https://github.com/tomczykhubert/porch/issues/83)) ([5842527](https://github.com/tomczykhubert/porch/commit/584252780f96b218aaeec1737041e43c169fd07e))
* **search:** fold diacritics with one table for all locales ([#82](https://github.com/tomczykhubert/porch/issues/82)) ([b3653cb](https://github.com/tomczykhubert/porch/commit/b3653cb6b812bf3f95f099903a156734c1c024e8))
* **search:** search field and command palette ([#81](https://github.com/tomczykhubert/porch/issues/81)) ([27607c9](https://github.com/tomczykhubert/porch/commit/27607c942d0790cc1d4efd5076d53b66a328b503))
* **server:** serve icons from the deployer's icons directory ([#71](https://github.com/tomczykhubert/porch/issues/71)) ([760bcb3](https://github.com/tomczykhubert/porch/commit/760bcb3aa4518f5206a556e526236303fdc9f475))
* **session:** Service Worker serving the page and its files from its own cache ([#88](https://github.com/tomczykhubert/porch/issues/88)) ([7117a79](https://github.com/tomczykhubert/porch/commit/7117a7946dba0c1c5abc36c5f9000feec3e5ac32))
* **session:** session check on load and on return to the tab, and the user switch ([#89](https://github.com/tomczykhubert/porch/issues/89)) ([348a7eb](https://github.com/tomczykhubert/porch/commit/348a7eb902a163c9fce2f8d03c8a07dc093e2be8))
* **status:** status label per tile ([#78](https://github.com/tomczykhubert/porch/issues/78)) ([887da64](https://github.com/tomczykhubert/porch/commit/887da64d22f86b8708344ed8aa3f65b91c53d5c1))
* **ui:** a status label is only its glyph on every tile ([#154](https://github.com/tomczykhubert/porch/issues/154)) ([47c751b](https://github.com/tomczykhubert/porch/commit/47c751bb2c68f3c7b8434aa4c7a75ec8ea82efca))
* **ui:** Bento Glass look with dark and light themes ([#73](https://github.com/tomczykhubert/porch/issues/73)) ([ddaf86e](https://github.com/tomczykhubert/porch/commit/ddaf86e8893db8cba0e81adcd265997927f71b8f))
* **ui:** clock and weather card; locale files ([#76](https://github.com/tomczykhubert/porch/issues/76)) ([5672f0d](https://github.com/tomczykhubert/porch/commit/5672f0dfd9da4afa97029eeb054596a23994b15f))
* **ui:** draw app logos whole, without the coloured square ([#142](https://github.com/tomczykhubert/porch/issues/142)) ([67eb427](https://github.com/tomczykhubert/porch/commit/67eb427d8cafe1d82f4319a1593a852b0391634f))
* **ui:** render tabs, groups and tiles on the server ([#67](https://github.com/tomczykhubert/porch/issues/67)) ([13f323a](https://github.com/tomczykhubert/porch/commit/13f323a3b3a4597aecc3b0c367677cc3633093f4))
* **ui:** shortcuts in groups and the top bar ([#69](https://github.com/tomczykhubert/porch/issues/69)) ([2db2ce5](https://github.com/tomczykhubert/porch/commit/2db2ce554dc0fbb27ba82c2915b1a9a977c5f8f5))
* **ui:** theme switch in the top bar ([#77](https://github.com/tomczykhubert/porch/issues/77)) ([4afcd65](https://github.com/tomczykhubert/porch/commit/4afcd654071cade6166e8bb4e64c7c2344b792d4))
* **widgets:** AdGuard Home ([#95](https://github.com/tomczykhubert/porch/issues/95)) ([dee6a94](https://github.com/tomczykhubert/porch/commit/dee6a941a092d97ae44b25b8df25496f36b6a914))
* **widgets:** figures never in the cached page ([#115](https://github.com/tomczykhubert/porch/issues/115)) ([1885240](https://github.com/tomczykhubert/porch/commit/1885240f2ee0683dac307972d89cbefab8f830a9))
* **widgets:** Proxmox VE, and certificate options for every widget ([#91](https://github.com/tomczykhubert/porch/issues/91)) ([130a81d](https://github.com/tomczykhubert/porch/commit/130a81dbcb25499ce6dc0f067ae610a4f8e70389))
* **widgets:** shared store, widget interface and Immich ([#90](https://github.com/tomczykhubert/porch/issues/90)) ([c242091](https://github.com/tomczykhubert/porch/commit/c242091593ece07dcf3cb8b84339db2a98d203e9))


### Bug fixes

* **auth:** read every line of the groups header and refuse a second user line ([#160](https://github.com/tomczykhubert/porch/issues/160)) ([bbb82fe](https://github.com/tomczykhubert/porch/commit/bbb82fe5106235d93e18528bf3c6e7be4f7058a5))
* build with Go 1.27.5 to pick up six standard-library fixes ([#168](https://github.com/tomczykhubert/porch/issues/168)) ([8777c3b](https://github.com/tomczykhubert/porch/commit/8777c3b33cf49ef6edc29d89a614656eb605f6f6))
* **config:** report a key given twice ([#80](https://github.com/tomczykhubert/porch/issues/80)) ([d700991](https://github.com/tomczykhubert/porch/commit/d7009916507025ae421f6f2d20a911dd62ce776d))
* **config:** True and False with a capital letter decode as the opposite ([#157](https://github.com/tomczykhubert/porch/issues/157)) ([f236d4f](https://github.com/tomczykhubert/porch/commit/f236d4f865d288d42c1b3552e115cda0e05e46a8))
* **search:** keep text typed right after Esc ([#86](https://github.com/tomczykhubert/porch/issues/86)) ([8803dc3](https://github.com/tomczykhubert/porch/commit/8803dc3bd81479a22f4d1437341b357a1272769a))
* **sw:** store a page's icons with the page, before the cache is marked complete ([#136](https://github.com/tomczykhubert/porch/issues/136)) ([3169577](https://github.com/tomczykhubert/porch/commit/316957790637e28e35c8c6f825daa21908ba2635))
* **ui:** a status label beside a tile's name is only the glyph ([#143](https://github.com/tomczykhubert/porch/issues/143)) ([33e3a46](https://github.com/tomczykhubert/porch/commit/33e3a46c72c1ca286fb6ae573f463ff64bf848a0))
* **ui:** a widget tile's name keeps room for its status label ([#138](https://github.com/tomczykhubert/porch/issues/138)) ([e9508a7](https://github.com/tomczykhubert/porch/commit/e9508a7e259f9d39dc4a9621ae214b7883b58f45))
* **ui:** give the search palette its height in Safari ([#171](https://github.com/tomczykhubert/porch/issues/171)) ([ece3b2b](https://github.com/tomczykhubert/porch/commit/ece3b2bcf6e5c53fb51f71e21c2ba0686d389dd3))
* **ui:** refresh the statuses when the page is restored from the back-forward cache ([#158](https://github.com/tomczykhubert/porch/issues/158)) ([4429c2a](https://github.com/tomczykhubert/porch/commit/4429c2a2cbd925c6c926c4a375e8157ba5b49c79))
* **ui:** Space Grotesk waits for its file instead of falling back ([#141](https://github.com/tomczykhubert/porch/issues/141)) ([07282a8](https://github.com/tomczykhubert/porch/commit/07282a8f661784047eecab6dd5a6bdfb2dc030be))
* **ui:** tab switcher as tall as the links beside it; sizes in rem ([#75](https://github.com/tomczykhubert/porch/issues/75)) ([f6ed5fd](https://github.com/tomczykhubert/porch/commit/f6ed5fd75f13034ee3924a53352ca5b71f12fd2c))
* **widgets:** figures never run into their neighbour ([#125](https://github.com/tomczykhubert/porch/issues/125)) ([b589763](https://github.com/tomczykhubert/porch/commit/b589763f16695029e492279859c745e8ad4a13d1))
