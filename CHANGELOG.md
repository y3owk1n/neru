# Changelog

## [2.0.0](https://github.com/y3owk1n/neru/compare/v1.65.0...v2.0.0) (2026-12-26)


### ⚠ BREAKING CHANGES

* **config:** remove exec_shell and the hints Mission Control hooks, use general.shell and [hooks]
* **action:** remove mouse_down and mouse_up, use left_mouse_down and left_mouse_up
* **config:** refuse Shift chords named by the typed character, such as Shift+:
* **client:** move the Go module to github.com/y3owk1n/neru/v2

### Features

* **action:** remove mouse_down and mouse_up, use left_mouse_down and left_mouse_up ([@y3owk1n](https://github.com/y3owk1n)) ([7a97e28](https://github.com/y3owk1n/neru/commit/7a97e28d89dbe780df9c4d84f5b693127e92954d))
* **client:** move the Go module to github.com/y3owk1n/neru/v2 ([@y3owk1n](https://github.com/y3owk1n)) ([7a97e28](https://github.com/y3owk1n/neru/commit/7a97e28d89dbe780df9c4d84f5b693127e92954d))
* **config:** refuse Shift chords named by the typed character, such as Shift+: ([@y3owk1n](https://github.com/y3owk1n)) ([7a97e28](https://github.com/y3owk1n/neru/commit/7a97e28d89dbe780df9c4d84f5b693127e92954d))
* **config:** remove exec_shell and the hints Mission Control hooks, use general.shell and [hooks] ([@y3owk1n](https://github.com/y3owk1n)) ([7a97e28](https://github.com/y3owk1n/neru/commit/7a97e28d89dbe780df9c4d84f5b693127e92954d))
* **darwin:** follow Reduce Motion for the click indicator ([#2270](https://github.com/y3owk1n/neru/issues/2270)) ([@y3owk1n](https://github.com/y3owk1n)) ([5f8156c](https://github.com/y3owk1n/neru/commit/5f8156c81c92a3e9066b55e2c50cb6e2ffef21fb))
* **hints:** add options to move hint labels off the text they cover ([#2265](https://github.com/y3owk1n/neru/issues/2265)) ([@y3owk1n](https://github.com/y3owk1n)) ([94ab80d](https://github.com/y3owk1n/neru/commit/94ab80d6c6164323db019eac8eb3ce1b1451fa39))
* mark Linux and Windows as stable ([@y3owk1n](https://github.com/y3owk1n)) ([7a97e28](https://github.com/y3owk1n/neru/commit/7a97e28d89dbe780df9c4d84f5b693127e92954d))
* **systray:** add About, Open Config and shortcuts to the tray menu ([#2271](https://github.com/y3owk1n/neru/issues/2271)) ([@y3owk1n](https://github.com/y3owk1n)) ([45298a2](https://github.com/y3owk1n/neru/commit/45298a23250a7bcd5d6b310b641da9c301afd90f))
* **vim:** map Escape to &lt;Nop&gt; to stop it leaving vim mode ([#2246](https://github.com/y3owk1n/neru/issues/2246)) ([@y3owk1n](https://github.com/y3owk1n)) ([87262db](https://github.com/y3owk1n/neru/commit/87262db82f76b8c8b67089f1f479069288f9e901))
* **vision:** read dictionary pronunciations and place vim's cursor closer ([#2247](https://github.com/y3owk1n/neru/issues/2247)) ([@y3owk1n](https://github.com/y3owk1n)) ([0722477](https://github.com/y3owk1n/neru/commit/07224771d84cb0954bd15fcde7b03916dea90d60))


### Bug Fixes

* **darwin:** clear hints every time Mission Control closes ([#2260](https://github.com/y3owk1n/neru/issues/2260)) ([@y3owk1n](https://github.com/y3owk1n)) ([75bbae8](https://github.com/y3owk1n/neru/commit/75bbae8d2e1bdd68b136330d0dc5600e9d47f6c0))
* **darwin:** draw the app icon without a grey plate on macOS 27 ([#2274](https://github.com/y3owk1n/neru/issues/2274)) ([@y3owk1n](https://github.com/y3owk1n)) ([c819fb9](https://github.com/y3owk1n/neru/commit/c819fb9ee47c21b0eae918ed814e0f564d4998fa))
* **darwin:** open the config from the tray when no app handles .toml files ([#2272](https://github.com/y3owk1n/neru/issues/2272)) ([@y3owk1n](https://github.com/y3owk1n)) ([1cee3a0](https://github.com/y3owk1n/neru/commit/1cee3a0b908ef6b20336bf22f13b5ce38736eb95))
* **darwin:** say why Neru needs Accessibility ([#2273](https://github.com/y3owk1n/neru/issues/2273)) ([@y3owk1n](https://github.com/y3owk1n)) ([741e76c](https://github.com/y3owk1n/neru/commit/741e76c017e1d52a48365914284e2d605c9676c5))
* **darwin:** stop a source build from removing Neru.app's permissions ([#2268](https://github.com/y3owk1n/neru/issues/2268)) ([@y3owk1n](https://github.com/y3owk1n)) ([73aa651](https://github.com/y3owk1n/neru/commit/73aa651e5a266894121f99b93a93247bbcf46915))
* **darwin:** stop reporting a Choose Apps grant as full access on macOS 27.3 ([#2267](https://github.com/y3owk1n/neru/issues/2267)) ([@y3owk1n](https://github.com/y3owk1n)) ([681891f](https://github.com/y3owk1n/neru/commit/681891f9b98484d12a2e1cf51e70f65f6d93ce45))
* **hints:** copy text from contour and segment hints ([#2244](https://github.com/y3owk1n/neru/issues/2244)) ([@y3owk1n](https://github.com/y3owk1n)) ([dd72d05](https://github.com/y3owk1n/neru/commit/dd72d055e615329e76cb4e85a58a975e66f99b91))
* **linux:** keep key remaps working after a keyboard reconnects or Kanata restarts ([#2266](https://github.com/y3owk1n/neru/issues/2266)) ([@y3owk1n](https://github.com/y3owk1n)) ([762e566](https://github.com/y3owk1n/neru/commit/762e566802c53ddbe84cc9d3e94128579357b7fb))
* **linux:** return screen capture memory to the OS on Wayland ([#2254](https://github.com/y3owk1n/neru/issues/2254)) ([@y3owk1n](https://github.com/y3owk1n)) ([fb4b746](https://github.com/y3owk1n/neru/commit/fb4b746930f913fab100c784cfa4dd7d1b2ded05))
* **linux:** stop vision hints sometimes finding nothing on KDE ([#2259](https://github.com/y3owk1n/neru/issues/2259)) ([@y3owk1n](https://github.com/y3owk1n)) ([283aa6e](https://github.com/y3owk1n/neru/commit/283aa6e9aa17af6540f03b691b506cf136edac3a))
* **linux:** stop X11 hotkeys freezing on a config reload or app switch ([#2256](https://github.com/y3owk1n/neru/issues/2256)) ([@y3owk1n](https://github.com/y3owk1n)) ([0d58632](https://github.com/y3owk1n/neru/commit/0d58632f5649ddfa1483fb741a76c762be8183ac))
* stop a failed held-key move from shifting the next one ([#2257](https://github.com/y3owk1n/neru/issues/2257)) ([@y3owk1n](https://github.com/y3owk1n)) ([f867800](https://github.com/y3owk1n/neru/commit/f86780051aaadea9f1bea44aeee7252a7c1126d9))
* **vim:** select text with gs in Chrome and Electron apps ([#2234](https://github.com/y3owk1n/neru/issues/2234)) ([@y3owk1n](https://github.com/y3owk1n)) ([b89e9e7](https://github.com/y3owk1n/neru/commit/b89e9e797d8404d7b8a3dce620e13c52b44de8d4))
* **vision:** read bold headlines, headwords and rows cut by the window edge ([#2250](https://github.com/y3owk1n/neru/issues/2250)) ([@y3owk1n](https://github.com/y3owk1n)) ([7313b22](https://github.com/y3owk1n/neru/commit/7313b2279cb298324ec559cb93a43a9978eaca87))
* **vision:** read struck-through text, underlined Chinese and Japanese, and framed labels ([#2263](https://github.com/y3owk1n/neru/issues/2263)) ([@y3owk1n](https://github.com/y3owk1n)) ([d537844](https://github.com/y3owk1n/neru/commit/d5378445d9183db063e29792a91b3979cba1d7f2))
* **vision:** return memory to the OS after reading the screen ([#2253](https://github.com/y3owk1n/neru/issues/2253)) ([@y3owk1n](https://github.com/y3owk1n)) ([18d88aa](https://github.com/y3owk1n/neru/commit/18d88aaf54e78b1964821834a40c7c274387f318))
* **vision:** show hints on long large headings ([#2275](https://github.com/y3owk1n/neru/issues/2275)) ([@y3owk1n](https://github.com/y3owk1n)) ([86f860e](https://github.com/y3owk1n/neru/commit/86f860e1983f1d4adc805edf40f2285b6926d87b))

## [1.65.0](https://github.com/y3owk1n/neru/compare/v1.64.0...v1.65.0) (2026-12-18)


### Features

* **darwin:** log how long each key takes to reach the screen ([#2064](https://github.com/y3owk1n/neru/issues/2064)) ([4407362](https://github.com/y3owk1n/neru/commit/44073620051609432633593a9ef160b32124646b))
* **hints,darwin:** rescanning open hints when UI changes ([#2025](https://github.com/y3owk1n/neru/issues/2025)) ([6d3a392](https://github.com/y3owk1n/neru/commit/6d3a3921a483d8fcc9f915b87e9aa6f362c150ab))
* **hints,linux:** rescanning open hints when UI changes ([#2031](https://github.com/y3owk1n/neru/issues/2031)) ([26fbe47](https://github.com/y3owk1n/neru/commit/26fbe477ff2b2e26c1fa952123906ec33c07b573))
* **hints,windows:** rescanning open hints when UI changes ([#2030](https://github.com/y3owk1n/neru/issues/2030)) ([9dbbf07](https://github.com/y3owk1n/neru/commit/9dbbf07a79fbf8834c9adb7359c05861b1154cd9))
* log how long each key takes on Linux and Windows ([#2075](https://github.com/y3owk1n/neru/issues/2075)) ([7f63330](https://github.com/y3owk1n/neru/commit/7f633305173b7cf28e510deba5f157c7f365ade1))
* **systray:** add vim to the modes menu ([#2033](https://github.com/y3owk1n/neru/issues/2033)) ([9a4032a](https://github.com/y3owk1n/neru/commit/9a4032ab630a89c9eda3b68c341392e6ed58ebea))
* **vim:** match accented letters exactly in jump and search ([#2227](https://github.com/y3owk1n/neru/issues/2227)) ([2a74ca1](https://github.com/y3owk1n/neru/commit/2a74ca1728a3a86c7faa3ebdeb6e1e4c387b72a5))
* **vision:** read text with yomi instead of the platform OCR ([#2021](https://github.com/y3owk1n/neru/issues/2021)) ([c869fd7](https://github.com/y3owk1n/neru/commit/c869fd7796458108e574b45e49c62e84a49c36e2))


### Bug Fixes

* **accessibility:** label a half-visible element where it shows ([#2126](https://github.com/y3owk1n/neru/issues/2126)) ([e3e490e](https://github.com/y3owk1n/neru/commit/e3e490e81fd8cd5726c979c5b515bb55fb1472c7))
* **cli:** make doctor and services behave the same on every platform ([#2128](https://github.com/y3owk1n/neru/issues/2128)) ([2fa6d23](https://github.com/y3owk1n/neru/commit/2fa6d235f1a8d313258bb55caa9c5cda5ea218df))
* **cli:** refuse a feed modifier Neru does not know ([#2158](https://github.com/y3owk1n/neru/issues/2158)) ([2b8836f](https://github.com/y3owk1n/neru/commit/2b8836f1b7ec87dd00c8f9e1664aca39a1805378))
* **config:** keep hotkeys off in excluded apps after a failed reload ([#2052](https://github.com/y3owk1n/neru/issues/2052)) ([68a2d8c](https://github.com/y3owk1n/neru/commit/68a2d8c12a7e6359b33d98c726031f7cac46649a))
* **config:** stop a disabled monitor select mode taking its hotkey ([#2088](https://github.com/y3owk1n/neru/issues/2088)) ([ccf96f4](https://github.com/y3owk1n/neru/commit/ccf96f4daf53e69a776fac482235d2dfd9779834))
* **daemon:** show startup failures and config errors in an alert ([#2057](https://github.com/y3owk1n/neru/issues/2057)) ([fe7529b](https://github.com/y3owk1n/neru/commit/fe7529b78d7868397c6ee9fd4f1458ad5a166334))
* **darwin,vim:** time keys to the painted frame ([#2066](https://github.com/y3owk1n/neru/issues/2066)) ([bc71245](https://github.com/y3owk1n/neru/commit/bc712453666c229ba1b6f65f719d83fb48e33427))
* **darwin:** count double clicks with the system speed for every button ([#2162](https://github.com/y3owk1n/neru/issues/2162)) ([c94399a](https://github.com/y3owk1n/neru/commit/c94399a3f642d296765c49c26c89c19002416162))
* **darwin:** detect Mission Control on macOS 27 ([#2085](https://github.com/y3owk1n/neru/issues/2085)) ([5e85817](https://github.com/y3owk1n/neru/commit/5e8581780536f804aa5cba491da77bde259251cd))
* **darwin:** find tabs, switches and search fields by role ([#2114](https://github.com/y3owk1n/neru/issues/2114)) ([60e1215](https://github.com/y3owk1n/neru/commit/60e1215ef223d03ac142a57f45c55ceb382396ed))
* **darwin:** finish a drag where the button is released ([#2132](https://github.com/y3owk1n/neru/issues/2132)) ([f91c4f0](https://github.com/y3owk1n/neru/commit/f91c4f016e9871423595f66c4545e1cb9837abf2))
* **darwin:** keep the clickable roles filter with ignore_clickable_check ([#2178](https://github.com/y3owk1n/neru/issues/2178)) ([2bbb9f4](https://github.com/y3owk1n/neru/commit/2bbb9f429fd88a61aa64e608685014951a99c6ce))
* **darwin:** keep the keyboard working when neru loses accessibility ([#2058](https://github.com/y3owk1n/neru/issues/2058)) ([57b5256](https://github.com/y3owk1n/neru/commit/57b5256ddb320a2bd122906f813bfe9ba9f56c0e))
* **darwin:** keep the modifier on numpad keys in a mode ([#2160](https://github.com/y3owk1n/neru/issues/2160)) ([e9f9a62](https://github.com/y3owk1n/neru/commit/e9f9a62d8c7d9788e13705c92023d964f94176b4))
* **darwin:** make the first sticky tap after a chord count in a mode ([#2177](https://github.com/y3owk1n/neru/issues/2177)) ([6c39d47](https://github.com/y3owk1n/neru/commit/6c39d47d1bd2c5389b16a77f7464655b3b85b798))
* **darwin:** match passthrough blacklist entries spelled with an alias ([#2182](https://github.com/y3owk1n/neru/issues/2182)) ([59919fe](https://github.com/y3owk1n/neru/commit/59919fec6506c0e77149baa0404fd1bc58bcc3ce))
* **darwin:** open modes on the display under the cursor's top row ([#2185](https://github.com/y3owk1n/neru/issues/2185)) ([e40504e](https://github.com/y3owk1n/neru/commit/e40504ef1715d0912e58b173360cfc0a7eadf3b7))
* **darwin:** open the permission list when macOS 27.3 shows no prompt ([#2225](https://github.com/y3owk1n/neru/issues/2225)) ([d80ae46](https://github.com/y3owk1n/neru/commit/d80ae46d5a94c9f6023c1c7bfb140c21d71ddde4))
* **darwin:** put the monitor name under the monitor select label ([#2130](https://github.com/y3owk1n/neru/issues/2130)) ([e4053dc](https://github.com/y3owk1n/neru/commit/e4053dc32d0f574260085a2a1fc3af1c88903bc8))
* **darwin:** quit dismiss an open alert instead of hanging ([#2060](https://github.com/y3owk1n/neru/issues/2060)) ([4242d5f](https://github.com/y3owk1n/neru/commit/4242d5fb2d95234059ef11ace7bbd08c71bcc781))
* **darwin:** read forward delete as Delete in a mode ([#2165](https://github.com/y3owk1n/neru/issues/2165)) ([1917f4c](https://github.com/y3owk1n/neru/commit/1917f4cdea64f744709bc8f2bce749a7f130fe0d))
* **darwin:** stop hints warm-up using CPU after every app switch ([#2028](https://github.com/y3owk1n/neru/issues/2028)) ([bca266a](https://github.com/y3owk1n/neru/commit/bca266a6ca1199781000913cb3707ed5602c6132))
* **darwin:** stop overlay draws waiting on the main thread ([#2050](https://github.com/y3owk1n/neru/issues/2050)) ([971b62e](https://github.com/y3owk1n/neru/commit/971b62ee4c7f3ea25d4c10e2deead283f49fa7a4))
* **darwin:** stop quit hanging on a hotkey refresh in progress ([#2059](https://github.com/y3owk1n/neru/issues/2059)) ([f69bbb7](https://github.com/y3owk1n/neru/commit/f69bbb74fcc5e078b340ecdaf25d9f3827645257))
* **darwin:** stop the grid vanishing for a frame on the first key ([#2067](https://github.com/y3owk1n/neru/issues/2067)) ([4ad374d](https://github.com/y3owk1n/neru/commit/4ad374dfde34de87ace3ed5344af17b432490c1d))
* **darwin:** turn the key taps back on when macOS disables them for user input ([#2051](https://github.com/y3owk1n/neru/issues/2051)) ([52fbdf5](https://github.com/y3owk1n/neru/commit/52fbdf5b7522de4d96446a4c47a31d1ca28683b0))
* **darwin:** type the layout's own symbols in hint search and vim ([#2187](https://github.com/y3owk1n/neru/issues/2187)) ([84d9610](https://github.com/y3owk1n/neru/commit/84d961046272f8840c68c89ff21ebb6886e9364c))
* **doctor:** report refused hotkeys and a macOS overlay that never came up ([#2056](https://github.com/y3owk1n/neru/issues/2056)) ([bc02255](https://github.com/y3owk1n/neru/commit/bc02255227eb3d541aadcf0f90468f06e6c02a56))
* **doctor:** report the Screen Recording permission ([#2223](https://github.com/y3owk1n/neru/issues/2223)) ([4e3239c](https://github.com/y3owk1n/neru/commit/4e3239ce4e8ebe5c20fdf09747055773d31a3506))
* **grid:** stop a NaN or infinite display scale breaking the grid ([#2080](https://github.com/y3owk1n/neru/issues/2080)) ([7271b50](https://github.com/y3owk1n/neru/commit/7271b50f2a7021389891b915f9c364dd96ddbce5))
* **hints:** reject when hints find nothing to label ([#2046](https://github.com/y3owk1n/neru/issues/2046)) ([f48c303](https://github.com/y3owk1n/neru/commit/f48c3032f98c6a5859776a81b807db3dd1f5cc0f))
* **hints:** stop stacking menu extra hints on macOS 27 ([#2084](https://github.com/y3owk1n/neru/issues/2084)) ([b7788dd](https://github.com/y3owk1n/neru/commit/b7788dd37cd5660888b6c901ed832824b98c6992))
* **ipc:** refuse a second daemon while one is starting ([#2049](https://github.com/y3owk1n/neru/issues/2049)) ([bb33350](https://github.com/y3owk1n/neru/commit/bb33350c9c97ca85ade5403847dcb9f726d7864d))
* **linux,windows:** move the cursor in points on scaled displays ([#2124](https://github.com/y3owk1n/neru/issues/2124)) ([236f1e3](https://github.com/y3owk1n/neru/commit/236f1e3b5ad317615db0260204195288e76708a8))
* **linux:** avoid a race on shutdown in keyboard hotplug detection ([#2079](https://github.com/y3owk1n/neru/issues/2079)) ([487c9d3](https://github.com/y3owk1n/neru/commit/487c9d35ba8399ae501a37779bee806945d2fba5))
* **linux:** bring Wayland hotkeys back when their listener stops mid-session ([#2061](https://github.com/y3owk1n/neru/issues/2061)) ([3c72701](https://github.com/y3owk1n/neru/commit/3c727016f49b635dbd73ed779f7561f314a396ec))
* **linux:** center overlay text on its line, not its ink ([#2193](https://github.com/y3owk1n/neru/issues/2193)) ([63b0d24](https://github.com/y3owk1n/neru/commit/63b0d24c75f7c6856780a77eddc6248af3e063af))
* **linux:** check the font before drawing X11 overlay text ([#2055](https://github.com/y3owk1n/neru/issues/2055)) ([9b7c015](https://github.com/y3owk1n/neru/commit/9b7c015a41d919db1a58f0cd1fa1036ea87a7326))
* **linux:** count the first sticky modifier tap after a mode switch ([#2172](https://github.com/y3owk1n/neru/issues/2172)) ([e8a4333](https://github.com/y3owk1n/neru/commit/e8a4333b5ad4089d7db48c7e3a5dc95a711780f0))
* **linux:** count the first sticky modifier tap in an X11 mode ([#2169](https://github.com/y3owk1n/neru/issues/2169)) ([0803b26](https://github.com/y3owk1n/neru/commit/0803b261d8883d756e678519ffeff07deba7f31e))
* **linux:** draw no monitor select border at border_width 0 ([#2133](https://github.com/y3owk1n/neru/issues/2133)) ([717413d](https://github.com/y3owk1n/neru/commit/717413d2631cbbb0e91264f5bab4e63d08d1a990))
* **linux:** feed Delete as backspace and accept Insert ([#2115](https://github.com/y3owk1n/neru/issues/2115)) ([73be839](https://github.com/y3owk1n/neru/commit/73be83920c9aa968518a7063ae88c3c2e5926c34))
* **linux:** handle a passed-through chord in order with the keys around it ([#2170](https://github.com/y3owk1n/neru/issues/2170)) ([cdf256c](https://github.com/y3owk1n/neru/commit/cdf256c34389afde70e9cd776b45cd81cce32d2d))
* **linux:** honour a zero grid transition and round square click indicators ([#2118](https://github.com/y3owk1n/neru/issues/2118)) ([fb2aa6e](https://github.com/y3owk1n/neru/commit/fb2aa6e14ff208b3cbd6d40b3a8e28b9be679744))
* **linux:** keep the first fed key after the daemon starts on Wayland ([#2198](https://github.com/y3owk1n/neru/issues/2198)) ([d4794dc](https://github.com/y3owk1n/neru/commit/d4794dc394f4e5459df1b02c9b9b333251e8ab89))
* **linux:** keep the modifier on numpad keys and Delete in a mode on X11 ([#2161](https://github.com/y3owk1n/neru/issues/2161)) ([4ce52c4](https://github.com/y3owk1n/neru/commit/4ce52c4043aa9bd9ecda2e79f1fcf372e9d595c9))
* **linux:** keep the scroll indicator on screen from the first scroll ([#2136](https://github.com/y3owk1n/neru/issues/2136)) ([27063ca](https://github.com/y3owk1n/neru/commit/27063ca32a2e18d20e22843e4dbd7d021c823db2))
* **linux:** leave a running hotkey listener alone while it has no keyboards ([#2063](https://github.com/y3owk1n/neru/issues/2063)) ([de3baae](https://github.com/y3owk1n/neru/commit/de3baae1caaa07310451157f5c3949b1ed5d053d))
* **linux:** leave recursive grid cells clear with a transparent highlight ([#2137](https://github.com/y3owk1n/neru/issues/2137)) ([fd957a6](https://github.com/y3owk1n/neru/commit/fd957a6dbec8412aa5e5c0abc4e3062a80ac5f62))
* **linux:** name dead keys like Wayland in modes on X11 ([#2207](https://github.com/y3owk1n/neru/issues/2207)) ([2fb5e6e](https://github.com/y3owk1n/neru/commit/2fb5e6e3d7f3fbd2c1a2214c7543a379b55b5000))
* **linux:** name keys the same way in the Wayland overlay fallback ([#2181](https://github.com/y3owk1n/neru/issues/2181)) ([452c54b](https://github.com/y3owk1n/neru/commit/452c54bb37b66308287a81bd379156fe47dedc06))
* **linux:** name Shift with a symbol by its key, as macOS and Windows do ([#2119](https://github.com/y3owk1n/neru/issues/2119)) ([1df8fb0](https://github.com/y3owk1n/neru/commit/1df8fb037d63ac0c734f4110cb5b92b0e050aa2c))
* **linux:** read accented keys outside Latin-1 in modes on X11 ([#2204](https://github.com/y3owk1n/neru/issues/2204)) ([52a23a8](https://github.com/y3owk1n/neru/commit/52a23a84ac3aabe87d1e1fbaa17af41ad8a0c197))
* **linux:** read numpad Enter as Return in a mode on X11 ([#2157](https://github.com/y3owk1n/neru/issues/2157)) ([8a63a55](https://github.com/y3owk1n/neru/commit/8a63a5581e06c1716e355cfef1cc4cb95906670e))
* **linux:** round monitor-select padding like Windows ([#2109](https://github.com/y3owk1n/neru/issues/2109)) ([0bbb4de](https://github.com/y3owk1n/neru/commit/0bbb4de3813b39b4e650a7e934974e0d59d0198b))
* **linux:** round the mode and sticky indicators like macOS and Windows ([#2116](https://github.com/y3owk1n/neru/issues/2116)) ([50c0c9d](https://github.com/y3owk1n/neru/commit/50c0c9ded225983d4fcf416b12759b9b5425b9bb))
* **linux:** scale hint boundary corners with the display on X11 ([#2138](https://github.com/y3owk1n/neru/issues/2138)) ([e4db316](https://github.com/y3owk1n/neru/commit/e4db3166d40f63123a766c149bfa859150e11e12))
* **linux:** scroll Wayland by exact distance and stop losing the next scroll ([#2122](https://github.com/y3owk1n/neru/issues/2122)) ([30927b5](https://github.com/y3owk1n/neru/commit/30927b586c03c679e830f769f908f72bd315125d))
* **linux:** show monitor select panels on X11 ([#2134](https://github.com/y3owk1n/neru/issues/2134)) ([dd90052](https://github.com/y3owk1n/neru/commit/dd900520e8172b7b7a4f912b096a502bd45669f9))
* **linux:** size vim mode for the display scale on X11 ([#2139](https://github.com/y3owk1n/neru/issues/2139)) ([9d59c89](https://github.com/y3owk1n/neru/commit/9d59c8941fc75aa299b3c83b9c9427a13b2d4635))
* **linux:** start without tesseract installed ([#2176](https://github.com/y3owk1n/neru/issues/2176)) ([e047e60](https://github.com/y3owk1n/neru/commit/e047e60e8f66fc06923d247fa985f56717cafb2a))
* **linux:** stop a click from leaving the mode stuck on KDE Wayland ([#2224](https://github.com/y3owk1n/neru/issues/2224)) ([0914d6d](https://github.com/y3owk1n/neru/commit/0914d6d20bd29d01c6d3e7a744c1975cb23c8410))
* **linux:** stop a sticky Super tap from opening the launcher on Wayland ([#2179](https://github.com/y3owk1n/neru/issues/2179)) ([c9f0db4](https://github.com/y3owk1n/neru/commit/c9f0db4a5fc5fc17d31a9ca6bc5e9fcaa2d3db77))
* **linux:** stop warning that key feeding is off when uinput can type ([#2199](https://github.com/y3owk1n/neru/issues/2199)) ([a8586b3](https://github.com/y3owk1n/neru/commit/a8586b35868ffebfd1556c03923db7a3c42c0661))
* **linux:** stop X11 clicks opening a second display connection ([#2054](https://github.com/y3owk1n/neru/issues/2054)) ([861bbfe](https://github.com/y3owk1n/neru/commit/861bbfec7d7c444990b1e26c33a86a4304000306))
* **linux:** tap F15 instead of KEY_UNKNOWN in the evdev proxy ([#2201](https://github.com/y3owk1n/neru/issues/2201)) ([a3aff17](https://github.com/y3owk1n/neru/commit/a3aff17305674b9d05dc695c90ec1677f0bf0434))
* **linux:** type fed characters with the keyboard layout ([#2189](https://github.com/y3owk1n/neru/issues/2189)) ([5d33e6a](https://github.com/y3owk1n/neru/commit/5d33e6a1ca869fa593a0e81b98326cda7396b842))
* **modes:** leave a mode on Escape with a modifier still held ([#2200](https://github.com/y3owk1n/neru/issues/2200)) ([7e4ad34](https://github.com/y3owk1n/neru/commit/7e4ad347a92d4d03b67461b8969f0da54a19c4ec))
* **modes:** let global function key bindings fire inside a mode ([#2131](https://github.com/y3owk1n/neru/issues/2131)) ([6370cea](https://github.com/y3owk1n/neru/commit/6370cea6567a0c4ef6c3c09ea362daf4ed8dba89))
* **modes:** move_monitor cycles displays in monitor_select's order ([#2123](https://github.com/y3owk1n/neru/issues/2123)) ([18ccdc7](https://github.com/y3owk1n/neru/commit/18ccdc759c8d76b27e58e30090645806386be394))
* **modes:** show one monitor_select panel for mirrored displays ([#2184](https://github.com/y3owk1n/neru/issues/2184)) ([0399439](https://github.com/y3owk1n/neru/commit/039943984e6d34b5bdbce3d062f72785f84b16a5))
* **modes:** stop a held modifier from passing as a sticky tap on Windows ([#2112](https://github.com/y3owk1n/neru/issues/2112)) ([e90f7cb](https://github.com/y3owk1n/neru/commit/e90f7cbc104a3556903d5475cd81d71423c44ede))
* **modes:** stop the smooth cursor glide before a button action ([#2180](https://github.com/y3owk1n/neru/issues/2180)) ([eb78aac](https://github.com/y3owk1n/neru/commit/eb78aacdb4d3fece9a2af44bf1aea02908dcae9d))
* name every display uniquely and use the nearest one off screen ([#2127](https://github.com/y3owk1n/neru/issues/2127)) ([dc49a09](https://github.com/y3owk1n/neru/commit/dc49a09504ff78e2d7562941f68c740679f85f67))
* **overlay,linux,windows:** colour only the typed prefix and centre indicators ([#2121](https://github.com/y3owk1n/neru/issues/2121)) ([e22f779](https://github.com/y3owk1n/neru/commit/e22f77920cf9d35916e676f93ea90e24fa5fe910))
* **overlay,linux,windows:** keep indicator badges from the screen edge ([#2135](https://github.com/y3owk1n/neru/issues/2135)) ([b7b0343](https://github.com/y3owk1n/neru/commit/b7b034323f2296eb2b622998cc0447771435e74c))
* **overlay:** consistent size hint badges, indicators and the search box ([#2120](https://github.com/y3owk1n/neru/issues/2120)) ([7b51cdb](https://github.com/y3owk1n/neru/commit/7b51cdb10746955ecc8880c907c11a8fe399f43f))
* **overlay:** draw subgrid labels at the grid's size on every platform ([#2129](https://github.com/y3owk1n/neru/issues/2129)) ([f30d425](https://github.com/y3owk1n/neru/commit/f30d425fd1f9e57dc15c2757ae64910dd3dce271))
* **overlay:** ease the click indicator with the macOS curves ([#2191](https://github.com/y3owk1n/neru/issues/2191)) ([953c072](https://github.com/y3owk1n/neru/commit/953c072965b6364e0378e25218dca736749abbc7))
* **overlay:** fade the click indicator as one layer on Linux and Windows ([#2153](https://github.com/y3owk1n/neru/issues/2153)) ([1b22d72](https://github.com/y3owk1n/neru/commit/1b22d72b4ef103a07ca0a5b84a0a8b88c1af8d19))
* **overlay:** round vim marks and size vim labels as macOS does ([#2192](https://github.com/y3owk1n/neru/issues/2192)) ([93fb45f](https://github.com/y3owk1n/neru/commit/93fb45f63a2703d2869040fcbf1b38c0cf1c6fe0))
* **overlay:** scale the click indicator's border with it on Linux and Windows ([#2148](https://github.com/y3owk1n/neru/issues/2148)) ([0ed0c7a](https://github.com/y3owk1n/neru/commit/0ed0c7a6122a9e57a3b3853b78e3cd4ae8840316))
* **overlay:** scale vim mode's gaps with the display on Linux and Windows ([#2141](https://github.com/y3owk1n/neru/issues/2141)) ([03e9b35](https://github.com/y3owk1n/neru/commit/03e9b3591348d8e74aa2eca69a828cae1f215e2a))
* **sequence:** keep a failed step's reply out of the log ([#2048](https://github.com/y3owk1n/neru/issues/2048)) ([44ec35a](https://github.com/y3owk1n/neru/commit/44ec35a2c210dc477de46a472fa88e2e7355a5f7))
* **systray:** keep mode items in step with config and pause state ([#2032](https://github.com/y3owk1n/neru/issues/2032)) ([1d4bf40](https://github.com/y3owk1n/neru/commit/1d4bf402c2735e57a7f93c42732c91746b0f37aa))
* **systray:** stop the tray showing a stale state ([#2045](https://github.com/y3owk1n/neru/issues/2045)) ([a4cc062](https://github.com/y3owk1n/neru/commit/a4cc062af634aade8cb3abb1d196a44b5155bede))
* **vim,darwin:** read text where it is on non-Retina displays ([#2047](https://github.com/y3owk1n/neru/issues/2047)) ([ff77e3f](https://github.com/y3owk1n/neru/commit/ff77e3fca7171ae2dc439ca97100678b542e14fa))
* **vision:** place Windows OCR's CJK characters from their boxes ([#2226](https://github.com/y3owk1n/neru/issues/2226)) ([420031f](https://github.com/y3owk1n/neru/commit/420031fcabc06b74c33f43320675a2e8c0853fe2))
* **windows:** ease the mouse action indicator like Linux ([#2108](https://github.com/y3owk1n/neru/issues/2108)) ([91b61ed](https://github.com/y3owk1n/neru/commit/91b61ed0791f5ca6c897d522b7b389db0ad11dca))
* **windows:** hide the sticky modifiers badge when the modifier is released ([#2074](https://github.com/y3owk1n/neru/issues/2074)) ([6a2f955](https://github.com/y3owk1n/neru/commit/6a2f9557d17b2a92000ea00c3d141f59d9d45de6))
* **windows:** keep dead keys out of the app while a mode is open ([#2209](https://github.com/y3owk1n/neru/issues/2209)) ([26d1634](https://github.com/y3owk1n/neru/commit/26d16341e4d82221baf5b5fa1d4ad7f37be521d3))
* **windows:** keep large corner radii round on the software renderer ([#2149](https://github.com/y3owk1n/neru/issues/2149)) ([aa15903](https://github.com/y3owk1n/neru/commit/aa15903892b582c25df5a2b70d13c8c824fc1b54))
* **windows:** keep released modifiers up after a drag ([#2183](https://github.com/y3owk1n/neru/issues/2183)) ([23c73bd](https://github.com/y3owk1n/neru/commit/23c73bd658062be7ab4dc48da5121ceadfab1502))
* **windows:** keep the held-key glide at speed while a button is held ([#2113](https://github.com/y3owk1n/neru/issues/2113)) ([ccac08b](https://github.com/y3owk1n/neru/commit/ccac08b2d10b17f1de5019c479632802f41e1129))
* **windows:** paint hint search keystrokes once ([#2140](https://github.com/y3owk1n/neru/issues/2140)) ([d1c1a70](https://github.com/y3owk1n/neru/commit/d1c1a702b4d298dc29f173b910dd99ecd9a87f17))
* **windows:** read accented keys in modes ([#2203](https://github.com/y3owk1n/neru/issues/2203)) ([528f9fe](https://github.com/y3owk1n/neru/commit/528f9fe433e5fe182c4128508b920241b016f254))
* **windows:** show the same hint search text as macOS and Linux ([#2117](https://github.com/y3owk1n/neru/issues/2117)) ([7d1e785](https://github.com/y3owk1n/neru/commit/7d1e7855a3b6f4fec8f8fb3362fe23c5d4dc7ffa))
* **windows:** stop a dead key with Ctrl or Shift from making it sticky ([#2206](https://github.com/y3owk1n/neru/issues/2206)) ([73061c4](https://github.com/y3owk1n/neru/commit/73061c420895b2aa378b6959f5577997a1c20e41))
* **windows:** stop a held right Ctrl from sticking or turning scrolls into zoom ([#2219](https://github.com/y3owk1n/neru/issues/2219)) ([f2215af](https://github.com/y3owk1n/neru/commit/f2215affe178d9a008ae7f8473c842f901f5e7d1))
* **windows:** stop a text read waiting past its deadline for the OCR engine ([#2073](https://github.com/y3owk1n/neru/issues/2073)) ([51ffa28](https://github.com/y3owk1n/neru/commit/51ffa28c771578d3e61056ab8e4c389374fee3ec))
* **windows:** stop arming sticky Alt or Win from opening the menu bar or Start ([#2175](https://github.com/y3owk1n/neru/issues/2175)) ([dda9a45](https://github.com/y3owk1n/neru/commit/dda9a45d061bbdf05da70525fbaa97535c0e080b))
* **windows:** stop feed mixing in the modifiers the user holds ([#2159](https://github.com/y3owk1n/neru/issues/2159)) ([a64a888](https://github.com/y3owk1n/neru/commit/a64a888d7da675750584e77b2bbbba6f06ea7512))
* **windows:** stop held Alt and Win from opening the menu bar or Start ([#2174](https://github.com/y3owk1n/neru/issues/2174)) ([2cd487b](https://github.com/y3owk1n/neru/commit/2cd487b263b51eec1fa1da3ca1f25aa7c1408769))
* **windows:** stop the click indicator waiting on the UI thread every frame ([#2150](https://github.com/y3owk1n/neru/issues/2150)) ([84c2922](https://github.com/y3owk1n/neru/commit/84c2922ccfe33860cbadba03adaf9f3185d54fe8))
* **windows:** type the layout's own symbols in hint search and vim ([#2186](https://github.com/y3owk1n/neru/issues/2186)) ([64bae99](https://github.com/y3owk1n/neru/commit/64bae99507171a378c6cc4aecd6f9dfbbe5722c3))
* word the config error alert the same on every platform ([#2125](https://github.com/y3owk1n/neru/issues/2125)) ([e6ae8af](https://github.com/y3owk1n/neru/commit/e6ae8af80878a5bcf818d269aca45141fe3c0c4d))
* word the startup alert and service status alike on every platform ([#2190](https://github.com/y3owk1n/neru/issues/2190)) ([7a9a29b](https://github.com/y3owk1n/neru/commit/7a9a29b83d904c368242503e3f0e6240ff008969))


### Performance Improvements

* **darwin:** make the first grid key faster ([#2069](https://github.com/y3owk1n/neru/issues/2069)) ([10be5af](https://github.com/y3owk1n/neru/commit/10be5af1abb1c4fb93e2eff087ea6ef0eb3e9987))
* **darwin:** reopen the grid without redrawing every cell ([#2065](https://github.com/y3owk1n/neru/issues/2065)) ([1cc2f5d](https://github.com/y3owk1n/neru/commit/1cc2f5d84c6a270aa25234e9166172a1834bb9b0))
* **darwin:** stop clicks stalling at random ([#2090](https://github.com/y3owk1n/neru/issues/2090)) ([6d2a005](https://github.com/y3owk1n/neru/commit/6d2a00574b2f68fc1d1ec85a47e316b543b925e3))
* **grid:** draw the grid once when it opens ([#2068](https://github.com/y3owk1n/neru/issues/2068)) ([abdd217](https://github.com/y3owk1n/neru/commit/abdd21705c7b914a9212cff70f38aa23772856ea))
* **hints:** open hints faster in Finder's column view ([#2040](https://github.com/y3owk1n/neru/issues/2040)) ([6a9afe0](https://github.com/y3owk1n/neru/commit/6a9afe06ef7f7103887f9f0c9d34f4c457297a98))
* **hints:** open menu bar hints faster on macOS ([#2042](https://github.com/y3owk1n/neru/issues/2042)) ([29f51c4](https://github.com/y3owk1n/neru/commit/29f51c46d5c51bbae7486e37ad31668d5b571a94))
* **windows:** check registered hotkeys with one lookup per chord ([#2164](https://github.com/y3owk1n/neru/issues/2164)) ([b434d8c](https://github.com/y3owk1n/neru/commit/b434d8c3a6e7c4909b8c48e5e710ff01e778c877))


### Improvements

* **systray:** show the screen share and scroll invert toggles as checkmarks ([#2034](https://github.com/y3owk1n/neru/issues/2034)) ([55cce74](https://github.com/y3owk1n/neru/commit/55cce74109cc974c89551f33ca5b79f6613300ff))
* **systray:** tell the user when a mode refuses or a reload succeeds ([#2035](https://github.com/y3owk1n/neru/issues/2035)) ([f4494cc](https://github.com/y3owk1n/neru/commit/f4494cc71df62b30fa4df8efb9ed2e2edbcedd07))

## [1.64.0](https://github.com/y3owk1n/neru/compare/v1.63.0...v1.64.0) (2026-11-30)


### Features

* **hints:** find hints in any script by typing their romanization ([#1997](https://github.com/y3owk1n/neru/issues/1997)) ([8d39057](https://github.com/y3owk1n/neru/commit/8d39057f392b0af3fd2ed0130551c4a6b96ff94b))
* **hints:** match the initials of words in hint search and vim jumps ([#2002](https://github.com/y3owk1n/neru/issues/2002)) ([9ed2dc1](https://github.com/y3owk1n/neru/commit/9ed2dc1808a406e40eb23f3b137898a68315f60d))
* **vim,windows:** use the account's cjk language if any ([#2004](https://github.com/y3owk1n/neru/issues/2004)) ([107f211](https://github.com/y3owk1n/neru/commit/107f211ae54113be870873eaa0bc69acbface249))
* **vim:** a Ctrl+V block is a rectangle on screen in any font ([#2014](https://github.com/y3owk1n/neru/issues/2014)) ([3175bbe](https://github.com/y3owk1n/neru/commit/3175bbe535f1c38683e61951cc80e348f2c8f362))
* **vim:** find text in any script by its romanization ([#1994](https://github.com/y3owk1n/neru/issues/1994)) ([c231e9f](https://github.com/y3owk1n/neru/commit/c231e9f79b9ce8a550b35f3b4cb0ce7123fad6a3))
* **vim:** h and l cross a gap between words in one step ([#2016](https://github.com/y3owk1n/neru/issues/2016)) ([e94d05e](https://github.com/y3owk1n/neru/commit/e94d05ecafbc0b73b0a978fd4f7bf2815a3cedc1))
* **vim:** j and k go straight down the screen in any font ([#2010](https://github.com/y3owk1n/neru/issues/2010)) ([1fcf870](https://github.com/y3owk1n/neru/commit/1fcf870ee60447f8bbf1e12980e38f4086a1f621))


### Bug Fixes

* **hints,darwin:** copy Chinese, Japanese and Korean text from vision hints ([#2013](https://github.com/y3owk1n/neru/issues/2013)) ([042c371](https://github.com/y3owk1n/neru/commit/042c37194583551adf5945a79502de520f8dd453))
* **hints,linux,windows:** stop vision hints doubling up on shapes inside text ([#2008](https://github.com/y3owk1n/neru/issues/2008)) ([4153285](https://github.com/y3owk1n/neru/commit/41532853ccacb65cfa3cef8688a7758d5ccc2ad5))
* **hints:** allow `session_action` in `--action copy_text` ([#2000](https://github.com/y3owk1n/neru/issues/2000)) ([cf45b81](https://github.com/y3owk1n/neru/commit/cf45b81e8a41af433b081fa79af7ed27208f8541))
* **hints:** label system menu extras on macOS 27 ([#1998](https://github.com/y3owk1n/neru/issues/1998)) ([043bee5](https://github.com/y3owk1n/neru/commit/043bee5e174603f3feb43694648159c3aadb4155))
* **linux:** stop indicator badges leaving holes in the overlay as they move ([#2020](https://github.com/y3owk1n/neru/issues/2020)) ([6426276](https://github.com/y3owk1n/neru/commit/6426276e117bec60fd8ebcbe875d080c30cbd028))
* **modes:** list only the actions a mode accepts when --action is wrong ([#2006](https://github.com/y3owk1n/neru/issues/2006)) ([77ddf5f](https://github.com/y3owk1n/neru/commit/77ddf5f41263dc1717edd5e641fec429c2ee4600))
* **modes:** stop a held hotkey stacking action sequences ([#2019](https://github.com/y3owk1n/neru/issues/2019)) ([4f6d28b](https://github.com/y3owk1n/neru/commit/4f6d28bea7376a66a309172d024ebbf485c6ca4b))
* **vim,linux,windows:** keep the cursor on CJK characters over a gradient ([#2009](https://github.com/y3owk1n/neru/issues/2009)) ([b5bfbc3](https://github.com/y3owk1n/neru/commit/b5bfbc3cf0dbd9c1644c6209675754fe5284fdb4))
* **vim:** keep typing into a jump until the screen is read ([#2001](https://github.com/y3owk1n/neru/issues/2001)) ([8aca1dd](https://github.com/y3owk1n/neru/commit/8aca1dd5e5a34a8247a0c163b56d0d5dd56d7f52))

## [1.63.0](https://github.com/y3owk1n/neru/compare/v1.62.0...v1.63.0) (2026-11-15)


### Features

* **cli:** add describe, schema and agent-guide ([#1983](https://github.com/y3owk1n/neru/issues/1983)) ([8113987](https://github.com/y3owk1n/neru/commit/81139875b3358470e827e101956e43b705b629d1))
* **hints:** alternate hands in multi-key hint labels ([#1944](https://github.com/y3owk1n/neru/issues/1944)) ([e108948](https://github.com/y3owk1n/neru/commit/e108948aa933ef83b47037e8bd84484bbd72fb43))
* **vim:** add vim mode ([#1921](https://github.com/y3owk1n/neru/issues/1921)) ([0870c99](https://github.com/y3owk1n/neru/commit/0870c99efaefc77aa74d8d728ee5b2df05e41b63))


### Bug Fixes

* glide held `move_mouse_relative` keys at the angle of their step ([#1948](https://github.com/y3owk1n/neru/issues/1948)) ([782797c](https://github.com/y3owk1n/neru/commit/782797c853a33e55697e449cff9511eb5dccd8bf))
* **linux:** draw hints and grids across the whole X11 desktop after it grows ([#1966](https://github.com/y3owk1n/neru/issues/1966)) ([4cb4ac6](https://github.com/y3owk1n/neru/commit/4cb4ac6ad02f181dc5b5e6798fff2c9058198f8a))
* **linux:** keep modifiers on clicks and scrolls on GNOME ([#1965](https://github.com/y3owk1n/neru/issues/1965)) ([59c1029](https://github.com/y3owk1n/neru/commit/59c1029a2277b68773c20b30f3a503bf4767dac3))
* **linux:** keep the first scroll after launch on Wayland ([#1956](https://github.com/y3owk1n/neru/issues/1956)) ([dd9ac4e](https://github.com/y3owk1n/neru/commit/dd9ac4e5cd0a95cb42634aa17ce0e1ed4f4b3672))
* **linux:** keep the overlay alive on a Wayland seat with no keyboard ([#1959](https://github.com/y3owk1n/neru/issues/1959)) ([09b7609](https://github.com/y3owk1n/neru/commit/09b7609d8bee5ccc641041b36cd8a10de11f7d79))
* **linux:** keep Wayland scrolls going the way they are sent under natural scrolling ([#1957](https://github.com/y3owk1n/neru/issues/1957)) ([0e4bddd](https://github.com/y3owk1n/neru/commit/0e4bddd44786862eb1cfcb2896460aa016bc1f32))
* **linux:** place niri window origins inside the tile border ([#1951](https://github.com/y3owk1n/neru/issues/1951)) ([d50d679](https://github.com/y3owk1n/neru/commit/d50d679ec2b7c6e5cdd2bc50c634a272d0d80d00))
* **linux:** read the keyboard layout on a Wayland seat that starts with no keyboard ([#1960](https://github.com/y3owk1n/neru/issues/1960)) ([5fd1c58](https://github.com/y3owk1n/neru/commit/5fd1c58646b321f953b6392c62737580f72d087a))
* **linux:** stop KDE dropping clicks made at the cursor ([#1963](https://github.com/y3owk1n/neru/issues/1963)) ([19d3cf1](https://github.com/y3owk1n/neru/commit/19d3cf120f5266ae1040b0f13bc353b10ddb865b))
* **linux:** stop Wayland overlays from losing keyboard input ([#1940](https://github.com/y3owk1n/neru/issues/1940)) ([c9a5e85](https://github.com/y3owk1n/neru/commit/c9a5e8589d2d78b179bd999adde74385651dc123))
* **nix:** stop the x86_64 Linux package segfaulting on current nixpkgs ([#1935](https://github.com/y3owk1n/neru/issues/1935)) ([86a0ddc](https://github.com/y3owk1n/neru/commit/86a0ddc6ad742bad2dea4ae37f0788bc0415ca82))
* **systray:** remove tooltip from the tray icon ([#1937](https://github.com/y3owk1n/neru/issues/1937)) ([078eb54](https://github.com/y3owk1n/neru/commit/078eb54f1e6258267eecc0acb286fb26d5af11b5))


### Improvements

* ease held-key glides in from rest and curve them on turns ([#1949](https://github.com/y3owk1n/neru/issues/1949)) ([d947135](https://github.com/y3owk1n/neru/commit/d9471358fad798e8547fde6ce16a66e2d7bfdabe))

## [1.62.0](https://github.com/y3owk1n/neru/compare/v1.61.0...v1.62.0) (2026-11-08)


### Features

* **grid:** add --no-subgrid flag to select a cell without the subgrid ([#1927](https://github.com/y3owk1n/neru/issues/1927)) ([c044540](https://github.com/y3owk1n/neru/commit/c044540a93287d9aee78be1be9419516d2a56c9d))
* **hints:** copy a hint's text to the clipboard with copy_text ([#1917](https://github.com/y3owk1n/neru/issues/1917)) ([cb101a8](https://github.com/y3owk1n/neru/commit/cb101a80802a6a548236e30e55bf674062160256))
* **hints:** pick a hint's action by the modifiers held on its last key ([#1915](https://github.com/y3owk1n/neru/issues/1915)) ([b1405e2](https://github.com/y3owk1n/neru/commit/b1405e2f3dbe9b048a4ddb772023876517485320))


### Bug Fixes

* **hints,darwin:** make copy text via vision more accurate ([#1918](https://github.com/y3owk1n/neru/issues/1918)) ([31acf29](https://github.com/y3owk1n/neru/commit/31acf29e1c2407602750e572e4342181ef8c5f04))
* **hints:** show hints for a window that runs past the screen edge ([#1928](https://github.com/y3owk1n/neru/issues/1928)) ([a64a277](https://github.com/y3owk1n/neru/commit/a64a2774477352eb32a7a296dfc217c8da3c25c9))
* **linux:** let X11 global hotkeys use symbol keys ([#1920](https://github.com/y3owk1n/neru/issues/1920)) ([2871d96](https://github.com/y3owk1n/neru/commit/2871d96cd37c6b3fe632d8f50ba292bba8576566))
* **snap:** ask for screen recording before a capture-strategy snap ([#1926](https://github.com/y3owk1n/neru/issues/1926)) ([6a50136](https://github.com/y3owk1n/neru/commit/6a50136c18f75924273c54c81960d1280c62fe76))

## [1.61.0](https://github.com/y3owk1n/neru/compare/v1.60.0...v1.61.0) (2026-11-02)


### Features

* add action snap to move the cursor onto the nearest element ([#1898](https://github.com/y3owk1n/neru/issues/1898)) ([02c96d6](https://github.com/y3owk1n/neru/commit/02c96d60f9b58daaafe2752322c7d654323a0238))
* **hints:** add refresh_hints action to rescan with the same flags ([#1886](https://github.com/y3owk1n/neru/issues/1886)) ([f1a7a89](https://github.com/y3owk1n/neru/commit/f1a7a89c00fe1b6fd66843928f34502f12c3c75b))
* **linux:** leave Neru's overlay out of screen captures ([#1901](https://github.com/y3owk1n/neru/issues/1901)) ([a28594f](https://github.com/y3owk1n/neru/commit/a28594fe5563afefb5515a81ea5ba1eb4a5714d2))
* **windows:** hide the overlay from screen shares ([#1900](https://github.com/y3owk1n/neru/issues/1900)) ([141f0f4](https://github.com/y3owk1n/neru/commit/141f0f42df472142187f1227a9cc7150a7514993))
* **windows:** leave Neru's own windows out of screen captures ([#1899](https://github.com/y3owk1n/neru/issues/1899)) ([0596ea3](https://github.com/y3owk1n/neru/commit/0596ea3e11c00f0c57725be46904daa28e1fbcbc))


### Bug Fixes

* **hints:** hint list items by default on windows and linux ([#1897](https://github.com/y3owk1n/neru/issues/1897)) ([4e51bc0](https://github.com/y3owk1n/neru/commit/4e51bc0ad84c74cb4a12b77859f600deb43c80f0))
* **hints:** keep filters when hints is re-run ([#1888](https://github.com/y3owk1n/neru/issues/1888)) ([9f49fdd](https://github.com/y3owk1n/neru/commit/9f49fdd07d74c9248459725ad739629c1596b629))
* **linux:** give up a wlroots capture when the caller's deadline does ([#1902](https://github.com/y3owk1n/neru/issues/1902)) ([e4e444e](https://github.com/y3owk1n/neru/commit/e4e444e1ceb661bcd5592a3aeef7c12db04856c1))
* **linux:** keep each desktop's screen-sharing grant apart ([#1903](https://github.com/y3owk1n/neru/issues/1903)) ([0e1daa6](https://github.com/y3owk1n/neru/commit/0e1daa68d626c910446ad85211ea5be61c04aade))
* **windows:** stop the previous mode's overlay flashing on a quick mode switch ([#1909](https://github.com/y3owk1n/neru/issues/1909)) ([6d0576c](https://github.com/y3owk1n/neru/commit/6d0576ce6ce2a05b95213488fdb1390800c4f170))


### Performance Improvements

* **darwin:** serve every global hotkey from one event tap ([#1890](https://github.com/y3owk1n/neru/issues/1890)) ([367b78d](https://github.com/y3owk1n/neru/commit/367b78d4874d6e1ecba4cbf54907c54dd2758e62))
* **darwin:** stop redrawing unchanged mode indicators ([#1894](https://github.com/y3owk1n/neru/issues/1894)) ([c9df0fb](https://github.com/y3owk1n/neru/commit/c9df0fb43034c1fd7b140006e039a3e9403dcd01))
* **hints:** find segment hints faster ([#1896](https://github.com/y3owk1n/neru/issues/1896)) ([21bbf6f](https://github.com/y3owk1n/neru/commit/21bbf6f4c4cb85dbea52e9f7b19ca3ad275555d3))
* **hints:** process contour hints screen images faster ([#1893](https://github.com/y3owk1n/neru/issues/1893)) ([72b875d](https://github.com/y3owk1n/neru/commit/72b875d091febce36907913948423805507381c0))
* **hints:** read only the role when checking a button for a menu ([#1892](https://github.com/y3owk1n/neru/issues/1892)) ([ce0d5ce](https://github.com/y3owk1n/neru/commit/ce0d5cec30f7d7e14650281798fef055bf66f843))
* **hints:** redraw narrowed labels without delay ([#1889](https://github.com/y3owk1n/neru/issues/1889)) ([6b79477](https://github.com/y3owk1n/neru/commit/6b7947724f5d93df9ec402f502c59526b648014c))
* **hints:** remove unnecessary accessibility calls ([#1891](https://github.com/y3owk1n/neru/issues/1891)) ([0e3ea97](https://github.com/y3owk1n/neru/commit/0e3ea97b38401926a67a90c3fc3ca011a783fd66))

## [1.60.0](https://github.com/y3owk1n/neru/compare/v1.59.0...v1.60.0) (2026-10-25)


### Features

* **config:** configurable primary modifiers ([#1854](https://github.com/y3owk1n/neru/issues/1854)) ([b553a66](https://github.com/y3owk1n/neru/commit/b553a660752382baf546d05eb45e6d1ebfca1d20))
* **config:** per-platform shell and keyboard layout ([#1856](https://github.com/y3owk1n/neru/issues/1856)) ([8067a80](https://github.com/y3owk1n/neru/commit/8067a80f2af219825c78cd556bfa01cb84426662))


### Bug Fixes

* **app:** unwind startup cleanly when an early phase fails ([#1862](https://github.com/y3owk1n/neru/issues/1862)) ([073fd59](https://github.com/y3owk1n/neru/commit/073fd5925f3b70810b1935cec8c4f279bd573fa4))
* **config:** check every hotkey table for conflicts ([#1865](https://github.com/y3owk1n/neru/issues/1865)) ([97b5ab5](https://github.com/y3owk1n/neru/commit/97b5ab53d4d11eecf2f3dce73d4e8a1e5671b13f))
* **config:** name the real ui key in grid validation errors ([#1864](https://github.com/y3owk1n/neru/issues/1864)) ([8effd9e](https://github.com/y3owk1n/neru/commit/8effd9e8139e3ae18f8b81cec80d23add29d4c17))
* **darwin:** never apply the reference keyboard layout off the main thread ([#1875](https://github.com/y3owk1n/neru/issues/1875)) ([7b08065](https://github.com/y3owk1n/neru/commit/7b080657b96bdfae65aa214dd5448cad629994e9))
* **darwin:** read keyboard layouts on the main thread ([#1881](https://github.com/y3owk1n/neru/issues/1881)) ([6282e67](https://github.com/y3owk1n/neru/commit/6282e6761e242adb91a978e94f74e89eb4ca44aa))
* **grid:** make grid sizing deterministic and tolerate a nil logger ([#1874](https://github.com/y3owk1n/neru/issues/1874)) ([cb15419](https://github.com/y3owk1n/neru/commit/cb15419ed3e6dc70b5a3b86e4ccb5cbdf0bb4a8d))
* **hints:** build the hints context when a reload enables hints ([#1878](https://github.com/y3owk1n/neru/issues/1878)) ([4360e4b](https://github.com/y3owk1n/neru/commit/4360e4b418aaf7d9e4b99b363bbb46f6ca28af78))
* **hints:** keep macOS hint-search callbacks in order ([#1869](https://github.com/y3owk1n/neru/issues/1869)) ([7e48720](https://github.com/y3owk1n/neru/commit/7e48720acf63b6503b3d6b49fa8d02ae82f503c0))
* **hints:** read vision settings from the generation snapshot ([#1863](https://github.com/y3owk1n/neru/issues/1863)) ([50f3770](https://github.com/y3owk1n/neru/commit/50f3770f74c46bdd764d6352d8a1f84303b1e6af))
* **ipc:** report close errors from the streaming and Go clients ([#1871](https://github.com/y3owk1n/neru/issues/1871)) ([ebcef23](https://github.com/y3owk1n/neru/commit/ebcef235c2357d4c78383329cb933e9479a95d57))
* **ipc:** report errors from closing the connection ([#1867](https://github.com/y3owk1n/neru/issues/1867)) ([b47c88c](https://github.com/y3owk1n/neru/commit/b47c88cccf833ac81e7324119815a3b1128ea554))
* **nix:** stop the Linux package segfaulting on current nixpkgs ([#1860](https://github.com/y3owk1n/neru/issues/1860)) ([0e600c1](https://github.com/y3owk1n/neru/commit/0e600c13c66e9ba16bc52acb9e969067427e72cc))
* **theme:** match theme fallbacks to the derived defaults ([#1866](https://github.com/y3owk1n/neru/issues/1866)) ([6752040](https://github.com/y3owk1n/neru/commit/6752040eebe9192a8a470347a4b197ae3808ec53))
* **windows:** free the tray icon bitmap when it has no pixels ([#1868](https://github.com/y3owk1n/neru/issues/1868)) ([7bf004d](https://github.com/y3owk1n/neru/commit/7bf004d3a79ed875275895c73ebf0b962cb004c7))
* **windows:** lock overlay bounds on every read and write ([#1876](https://github.com/y3owk1n/neru/issues/1876)) ([ec9dc36](https://github.com/y3owk1n/neru/commit/ec9dc36f0c4c28c9079da0026796c5ef48116007))

## [1.59.0](https://github.com/y3owk1n/neru/compare/v1.58.0...v1.59.0) (2026-10-18)


### Features

* **cli:** toggle a cycle list with --toggle ([#1842](https://github.com/y3owk1n/neru/issues/1842)) ([11b6e48](https://github.com/y3owk1n/neru/commit/11b6e4804e7dcc0b728b5c32c6411261879e4326))
* **hints:** add `--confirm-on-label` for search ([#1838](https://github.com/y3owk1n/neru/issues/1838)) ([9a0fbc7](https://github.com/y3owk1n/neru/commit/9a0fbc758006ff5964204b0c5a1eb3d4d6eb8b83))
* **hints:** add `segment` strategy ([#1809](https://github.com/y3owk1n/neru/issues/1809)) ([97c81c4](https://github.com/y3owk1n/neru/commit/97c81c44b57946c22b18e38878ebd28f400ee5a5))
* **hints:** detect button shapes in the vision strategy on Linux and Windows ([#1800](https://github.com/y3owk1n/neru/issues/1800)) ([2dd7779](https://github.com/y3owk1n/neru/commit/2dd7779ac142c1e19fa296b84edf09443ee4a8bc))
* **hints:** honour hints.max_depth on Linux and Windows ([#1788](https://github.com/y3owk1n/neru/issues/1788)) ([9644301](https://github.com/y3owk1n/neru/commit/964430175595edb8acd387560c8a4d8da23676eb))
* **hints:** honour ignore_clickable_check on Linux and Windows ([#1798](https://github.com/y3owk1n/neru/issues/1798)) ([58b43ad](https://github.com/y3owk1n/neru/commit/58b43ad1edaa7bb09623d26c9bdde9eec50bb738))
* **hints:** honour visible_check_enabled on Linux ([#1799](https://github.com/y3owk1n/neru/issues/1799)) ([cfcb4e0](https://github.com/y3owk1n/neru/commit/cfcb4e02747dac268b4d13a4d4d154c7b020fa75))
* **hints:** narrow a search by the label on last space separator ([#1837](https://github.com/y3owk1n/neru/issues/1837)) ([427ea06](https://github.com/y3owk1n/neru/commit/427ea06465a59de4260b24a45866a44784f8ba8a))
* **hints:** report source, identifier and focus, and skip disabled elements ([#1787](https://github.com/y3owk1n/neru/issues/1787)) ([b23012e](https://github.com/y3owk1n/neru/commit/b23012eb5902227fd78e74f8aff11495e5532a40))
* **hints:** type into hint search through a real text field on Wayland ([#1802](https://github.com/y3owk1n/neru/issues/1802)) ([4533bdb](https://github.com/y3owk1n/neru/commit/4533bdb6aebf9f59664cdb732ef6e77cb4262556))
* **hints:** type into hint search through a real text field on Windows ([#1803](https://github.com/y3owk1n/neru/issues/1803)) ([1927af4](https://github.com/y3owk1n/neru/commit/1927af496ac09fde0ec8482dccc325c00d92739e))
* **hints:** type into hint search through a real text field on X11 ([#1804](https://github.com/y3owk1n/neru/issues/1804)) ([2ef0970](https://github.com/y3owk1n/neru/commit/2ef0970bbc2a0d9547e27fb75af7489e417853bc))


### Bug Fixes

* **action:** end a held drag where a left click lands ([#1814](https://github.com/y3owk1n/neru/issues/1814)) ([d1fd4a2](https://github.com/y3owk1n/neru/commit/d1fd4a24aa5cb80e85af826d2fb0a07236621e3a))
* **cli:** allow `config set` to pass for depended settings ([#1820](https://github.com/y3owk1n/neru/issues/1820)) ([253be44](https://github.com/y3owk1n/neru/commit/253be44e47245e7c73aee92eece0f43100b3b3c3))
* **cli:** report properly when a mode failed to activate ([#1826](https://github.com/y3owk1n/neru/issues/1826)) ([69222f5](https://github.com/y3owk1n/neru/commit/69222f5a3c62802af09bcab55c9e7c9041109640))
* **cli:** show why the daemon refused in neru doctor ([#1824](https://github.com/y3owk1n/neru/issues/1824)) ([0ed2101](https://github.com/y3owk1n/neru/commit/0ed2101593a86f249cf3635ddb0ff9c0482e2163))
* **config:** apply excluded_apps changes on reload everywhere ([#1819](https://github.com/y3owk1n/neru/issues/1819)) ([0309787](https://github.com/y3owk1n/neru/commit/030978732ff96cd4c8f88213f79674e154dbaf15))
* **darwin:** build on the macOS 15 SDK again ([#1810](https://github.com/y3owk1n/neru/issues/1810)) ([f1aa79e](https://github.com/y3owk1n/neru/commit/f1aa79eb05be87e5e069eb4f3be9f9bcb9d546e7))
* **darwin:** ignore priming neru self on hint search ([#1825](https://github.com/y3owk1n/neru/issues/1825)) ([98e6ff7](https://github.com/y3owk1n/neru/commit/98e6ff7761dbf1fd925beb4701afa9dcaa6338b4))
* **darwin:** keep our own labels out of vision based scans ([#1821](https://github.com/y3owk1n/neru/issues/1821)) ([a8ccb56](https://github.com/y3owk1n/neru/commit/a8ccb563366663b14e39a01db4b71119d4226ce0))
* **darwin:** make tree priming cancellable with cap ([#1841](https://github.com/y3owk1n/neru/issues/1841)) ([2e36858](https://github.com/y3owk1n/neru/commit/2e36858d304b3fe657ec00c5002769dad093b604))
* **darwin:** make tree priming cancellable with cap ([#1841](https://github.com/y3owk1n/neru/issues/1841)) ([62412cc](https://github.com/y3owk1n/neru/commit/62412cc14f6883d88ae11cc2ae9dc1d506b865df))
* **darwin:** prevent crash on fewer element attributes returned ([#1815](https://github.com/y3owk1n/neru/issues/1815)) ([fbef0c7](https://github.com/y3owk1n/neru/commit/fbef0c7f367f960ae9c08ea86068742a648321e3))
* **darwin:** stay quit after Quit instead of being restarted by the login service ([#1813](https://github.com/y3owk1n/neru/issues/1813)) ([e3e7f07](https://github.com/y3owk1n/neru/commit/e3e7f078ae68e43aa28f2e04fab5b5ce6b7038da))
* **hints:** apply `detect_mission_control` on reload ([#1827](https://github.com/y3owk1n/neru/issues/1827)) ([d489b29](https://github.com/y3owk1n/neru/commit/d489b29bd54651ca701a2e7e3a2bb65dc7843508))
* **hints:** keep capital letters typed into hint search on Linux and Windows ([#1801](https://github.com/y3owk1n/neru/issues/1801)) ([e2bb9a8](https://github.com/y3owk1n/neru/commit/e2bb9a8dc14a9a62a4eabb43bc09ca615b180c87))
* **hints:** make Return in hint search select the match it confirmed ([#1831](https://github.com/y3owk1n/neru/issues/1831)) ([05f189d](https://github.com/y3owk1n/neru/commit/05f189dafe238b5cbbd61575fac9d67f5df5cf7d))
* **hints:** read element description and value on Linux and Windows ([#1786](https://github.com/y3owk1n/neru/issues/1786)) ([79e40a0](https://github.com/y3owk1n/neru/commit/79e40a00f9ff02eb5fe7c8c29e2cf4a5dbd0b020))
* **hints:** refresh old labels for visions on reactivate on Linux and Windows ([#1830](https://github.com/y3owk1n/neru/issues/1830)) ([43b7f65](https://github.com/y3owk1n/neru/commit/43b7f658863b120495bc67a737e5e4c817cfc805))
* **hints:** show hints after `move_monitor` ([#1822](https://github.com/y3owk1n/neru/issues/1822)) ([a1fb110](https://github.com/y3owk1n/neru/commit/a1fb110897aa0238ec31375c1b565f960d2554ad))
* **install:** stop the running daemon on update and uninstall instead of pausing it ([#1812](https://github.com/y3owk1n/neru/issues/1812)) ([5ca5a6d](https://github.com/y3owk1n/neru/commit/5ca5a6dffcb7f8c24d3a0334de40ff2d13f6328f))
* **linux:** capture rotated wlroots displays correctly ([#1823](https://github.com/y3owk1n/neru/issues/1823)) ([7eb9c69](https://github.com/y3owk1n/neru/commit/7eb9c6976e3ff766dbaa1a3f90e5dd0043128e7b))
* **linux:** hint GNOME apps whose name differs from their app id ([#1790](https://github.com/y3owk1n/neru/issues/1790)) ([e0d08c1](https://github.com/y3owk1n/neru/commit/e0d08c13945aa236082ad2dcbf793b1ab6f35b6e))
* **linux:** hint GTK 3 text fields ([#1784](https://github.com/y3owk1n/neru/issues/1784)) ([66de454](https://github.com/y3owk1n/neru/commit/66de4545326b631cb04cdbce55202d7b05a79ce8))
* **linux:** hint GTK 4 apps again and place them where the window position is known ([#1789](https://github.com/y3owk1n/neru/issues/1789)) ([4da72d3](https://github.com/y3owk1n/neru/commit/4da72d350a9fedb4e22305580e612a8503946909))
* **linux:** name the GNOME Shell extension while it is still connecting ([#1832](https://github.com/y3owk1n/neru/issues/1832)) ([f730d1e](https://github.com/y3owk1n/neru/commit/f730d1e86e44918a702abc77d5340d23cac7e5a1))
* **linux:** release keys a keyboard held when it disappears ([#1835](https://github.com/y3owk1n/neru/issues/1835)) ([8eace01](https://github.com/y3owk1n/neru/commit/8eace01756cfc85883e07f91014db772c0d97bf3))
* **linux:** report clicks and drags with no display backend ([#1828](https://github.com/y3owk1n/neru/issues/1828)) ([2bb1024](https://github.com/y3owk1n/neru/commit/2bb10241036d5d75e23e2ae0ae826587a7119006))
* **linux:** scroll left and right correctly ([#1811](https://github.com/y3owk1n/neru/issues/1811)) ([4a38a04](https://github.com/y3owk1n/neru/commit/4a38a04589b645904c95d82431f5333e479ee553))
* **windows:** keep COM out-parameters valid across a stack move ([#1818](https://github.com/y3owk1n/neru/issues/1818)) ([c5aac45](https://github.com/y3owk1n/neru/commit/c5aac45318bdbbfb97a4f6144129b8f3a37c8957))
* **windows:** scroll the full distance on large scrolls instead of wrapping ([#1817](https://github.com/y3owk1n/neru/issues/1817)) ([9bfdb94](https://github.com/y3owk1n/neru/commit/9bfdb94188354577e67f5b0c0e8b22590aa3ae6a))
* **windows:** stop commands hanging on the IPC pipe ([#1816](https://github.com/y3owk1n/neru/issues/1816)) ([fee5c61](https://github.com/y3owk1n/neru/commit/fee5c618b7eee52261298dfce9c6cc67a74f05c5))


### Performance Improvements

* **hints:** capture only the hinted region and cache the display list ([#1808](https://github.com/y3owk1n/neru/issues/1808)) ([5d1a5d8](https://github.com/y3owk1n/neru/commit/5d1a5d8e7ecfef8d166ef83bcfc847ceb0b1c8a1))
* **hints:** normalize search text once per hint scan ([#1829](https://github.com/y3owk1n/neru/issues/1829)) ([195f003](https://github.com/y3owk1n/neru/commit/195f003e9414808e7ada85faa68ce7bd97b6fa5a))

## [1.58.0](https://github.com/y3owk1n/neru/compare/v1.57.0...v1.58.0) (2026-10-12)


### Features

* add [hooks] for mode, focus, pause and reload events ([#1746](https://github.com/y3owk1n/neru/issues/1746)) ([c8d576e](https://github.com/y3owk1n/neru/commit/c8d576e712c4fe92a45ecbf52e1a3eae1a12ca02))
* add hooks and watch events for toggles, cursor slots, displays and lifecycle ([#1753](https://github.com/y3owk1n/neru/issues/1753)) ([1f449f6](https://github.com/y3owk1n/neru/commit/1f449f62fa401ba52868add695e2f0e59c5ff214))
* **cli:** add --json to doctor, roles and services status ([#1767](https://github.com/y3owk1n/neru/issues/1767)) ([27d4811](https://github.com/y3owk1n/neru/commit/27d481104dd7e55e65eeb3ae35c098533bc1f119))
* **cli:** add `neru watch` to stream status and events ([#1750](https://github.com/y3owk1n/neru/issues/1750)) ([3f3a6f5](https://github.com/y3owk1n/neru/commit/3f3a6f556198a853271ecf25a447936cf86eb2b8))
* **cli:** add neru query for displays, cursor, window, app and hints ([#1759](https://github.com/y3owk1n/neru/issues/1759)) ([de39c65](https://github.com/y3owk1n/neru/commit/de39c6582184592155abbe8eebb05d71f0def947))
* **config:** implement json schema for toml config ([#1763](https://github.com/y3owk1n/neru/issues/1763)) ([b02041b](https://github.com/y3owk1n/neru/commit/b02041b5433d6de1a1180b61e8ffd95f00d3984c))
* **config:** print config dump under the key names config.toml uses ([#1766](https://github.com/y3owk1n/neru/issues/1766)) ([26010dd](https://github.com/y3owk1n/neru/commit/26010ddcbb6f597124bd042eeb5107e4e63c1397))
* **config:** warn about keys that neru doesnt know ([#1764](https://github.com/y3owk1n/neru/issues/1764)) ([923c4ed](https://github.com/y3owk1n/neru/commit/923c4ed99dc1c1bb680dd0a2ca59b4d5dd88949a))
* **hints:** allow external tools supply the targets hints mode labels ([#1770](https://github.com/y3owk1n/neru/issues/1770)) ([8514f5c](https://github.com/y3owk1n/neru/commit/8514f5c0c415efdf7360218443bee7b7f0822bcf))
* **hints:** report each element's hint label in query hints ([#1769](https://github.com/y3owk1n/neru/issues/1769)) ([e59dee4](https://github.com/y3owk1n/neru/commit/e59dee4215efe71b1191e0b2c5f298d0ee77df1b))
* **hooks:** add the select event and on_select hook ([#1760](https://github.com/y3owk1n/neru/issues/1760)) ([5f52713](https://github.com/y3owk1n/neru/commit/5f5271302e623c5eca9b4130efbbd8f175cbb557))
* **ipc:** add an importable go client package ([#1768](https://github.com/y3owk1n/neru/issues/1768)) ([97a79a7](https://github.com/y3owk1n/neru/commit/97a79a743f8d3d23442ff3b030160e646ac403b1))
* **ipc:** add protocol version on ipc ([#1761](https://github.com/y3owk1n/neru/issues/1761)) ([5a9468d](https://github.com/y3owk1n/neru/commit/5a9468d9cbfba463d90e60be4de6056242a32b8b))
* **ipc:** allow filtered watch stream ([#1771](https://github.com/y3owk1n/neru/issues/1771)) ([ff4e848](https://github.com/y3owk1n/neru/commit/ff4e8488852bde55debbb35233901ea2a7bb80e5))
* **ipc:** publish a json schema for ipc replies and watch lines ([#1765](https://github.com/y3owk1n/neru/issues/1765)) ([76526d9](https://github.com/y3owk1n/neru/commit/76526d9b3f2dd9ab86b5b41bdd2a176eeaba1c88))
* **modes:** accept `move_mouse` as mode `--action` ([#1748](https://github.com/y3owk1n/neru/issues/1748)) ([e2d67d9](https://github.com/y3owk1n/neru/commit/e2d67d97161b5e4ac02784ac68c15b55c5ebea8b))
* **modes:** pass the selection to --on-exit steps via vars ([#1762](https://github.com/y3owk1n/neru/issues/1762)) ([521355a](https://github.com/y3owk1n/neru/commit/521355a4a7a29ac4b21eff9c82a17b5407a6a9f8))


### Bug Fixes

* **build:** stamp the man pages with the release version ([#1757](https://github.com/y3owk1n/neru/issues/1757)) ([94ffda3](https://github.com/y3owk1n/neru/commit/94ffda3f743202ad9d9c3aea7f5c672a891f9614))
* **cli:** make `neru services stop` keep the service stopped ([#1755](https://github.com/y3owk1n/neru/issues/1755)) ([592240e](https://github.com/y3owk1n/neru/commit/592240e9f44dbf32a217c1f495dc9ef5933b2253))
* **darwin:** detect mission control and it's hints properly ([#1745](https://github.com/y3owk1n/neru/issues/1745)) ([6adbb9d](https://github.com/y3owk1n/neru/commit/6adbb9d70f21bad1e275dd8babf5fbf2dc7d1d95))
* **darwin:** hint Stage Manager's strip ([#1747](https://github.com/y3owk1n/neru/issues/1747)) ([b93858d](https://github.com/y3owk1n/neru/commit/b93858dd8e8282aad86da1c31f88170235642168))
* **darwin:** more autoreleasepool that are missing ([#1776](https://github.com/y3owk1n/neru/issues/1776)) ([35d94ad](https://github.com/y3owk1n/neru/commit/35d94add42f9bdfcb5fba350aa4d35605f928480))
* **darwin:** stop the daemon crashing on quit with monitor_select open ([#1754](https://github.com/y3owk1n/neru/issues/1754)) ([baa0ab8](https://github.com/y3owk1n/neru/commit/baa0ab85880ebc805ee6c0096eecdb9538c0040e))
* ensure config set, health, toggle-screen-share and the config timeouts behave consistently ([#1773](https://github.com/y3owk1n/neru/issues/1773)) ([b793e7a](https://github.com/y3owk1n/neru/commit/b793e7a01b6d3fc13a156bbdd7d8692dc330341c))
* **ipc:** refuse a disabled mode ([#1737](https://github.com/y3owk1n/neru/issues/1737)) ([8db242b](https://github.com/y3owk1n/neru/commit/8db242bf86b50701dc94be80ab6d2fe34d3dd26c))
* **linux:** stop native leaks in the overlay, keymap and accessibility paths ([#1778](https://github.com/y3owk1n/neru/issues/1778)) ([fca5ec1](https://github.com/y3owk1n/neru/commit/fca5ec119b77be74d0700405533ec99f8f9700c3))
* **modes:** refuse --on-exit with --repeat ([#1758](https://github.com/y3owk1n/neru/issues/1758)) ([53d7f68](https://github.com/y3owk1n/neru/commit/53d7f68e6a6e59c15f8b56b4d2341e068c814ebe))
* **modes:** report a mode switch that fails to open as a canceled exit ([#1780](https://github.com/y3owk1n/neru/issues/1780)) ([7652a39](https://github.com/y3owk1n/neru/commit/7652a39e555d7a3f9bdb1b077bd023c32a1b5e70))
* stop exec steps from waiting on and holding output of background commands ([#1777](https://github.com/y3owk1n/neru/issues/1777)) ([74c7458](https://github.com/y3owk1n/neru/commit/74c745826ed609423788fac384a6ccdea78b07a3))

## [1.57.0](https://github.com/y3owk1n/neru/compare/v1.56.0...v1.57.0) (2026-10-04)


### Features

* **hints:** add exit-on-unmatched flag to dismiss overlay on unmatched key ([#1718](https://github.com/y3owk1n/neru/issues/1718)) ([1c47ad5](https://github.com/y3owk1n/neru/commit/1c47ad529dca1fc64f3ace01f19bb50b2b3c0d3a))


### Bug Fixes

* **accessibility:** skip tccutil reset when access is already granted ([#1721](https://github.com/y3owk1n/neru/issues/1721)) ([547ece3](https://github.com/y3owk1n/neru/commit/547ece320171b172a5c726c8e8b0c4c62441e7ba))
* **darwin,overlay:** place grid label characters where the font puts them ([#1727](https://github.com/y3owk1n/neru/issues/1727)) ([519a693](https://github.com/y3owk1n/neru/commit/519a69338d092618544cb63f7907c9f1e095f13e))
* **darwin:** ensure autorelease on posted mouse and key event ([#1730](https://github.com/y3owk1n/neru/issues/1730)) ([a845c1a](https://github.com/y3owk1n/neru/commit/a845c1af4237086f5ab806b23cdbc1713b1732b0))
* **darwin:** restore overlays on every Space after a fullscreen video ([#1729](https://github.com/y3owk1n/neru/issues/1729)) ([99df1e0](https://github.com/y3owk1n/neru/commit/99df1e0e668504316a973054239415686c92ffd2))
* **modes:** sort per-mode hotkey lookup with consistent modifier orders ([#1734](https://github.com/y3owk1n/neru/issues/1734)) ([fac8776](https://github.com/y3owk1n/neru/commit/fac8776374d9051986b820482092f5c74e31cf36))


### Performance Improvements

* **darwin,overlay:** improve overlay memory and faster activation ([#1726](https://github.com/y3owk1n/neru/issues/1726)) ([cca76da](https://github.com/y3owk1n/neru/commit/cca76da0794fb61656e3b7396f9169b5bd887a39))
* **windows,overlay:** release hidden overlay surfaces ([#1728](https://github.com/y3owk1n/neru/issues/1728)) ([0388561](https://github.com/y3owk1n/neru/commit/03885619f95f115fdef474dd76eedc053283fef1))


### Improvements

* **log:** make daemon logs quieter and consistent ([#1732](https://github.com/y3owk1n/neru/issues/1732)) ([2483fc1](https://github.com/y3owk1n/neru/commit/2483fc11c9ae1c9c3f8bafa453841b6c6afbccce))
* **log:** readable one-line console logs ([#1731](https://github.com/y3owk1n/neru/issues/1731)) ([8dac12e](https://github.com/y3owk1n/neru/commit/8dac12ebad0f2ee7380ec2791cbafbd9ec06d174))

## [1.56.0](https://github.com/y3owk1n/neru/compare/v1.55.0...v1.56.0) (2026-09-28)


### Features

* force the keyboard layout on Linux and Windows, and list layouts in neru doctor ([#1715](https://github.com/y3owk1n/neru/issues/1715)) ([779ef0c](https://github.com/y3owk1n/neru/commit/779ef0c597792c8745dd80422a876e133ea79423))


### Bug Fixes

* **linux:** keep Wayland bindings on a Latin layout while another language is active ([#1709](https://github.com/y3owk1n/neru/issues/1709)) ([08c53d9](https://github.com/y3owk1n/neru/commit/08c53d9280ec313d769c87c2682a9a6f5eb5a1fd))
* **linux:** keep X11 bindings on a Latin layout while another language is active ([#1711](https://github.com/y3owk1n/neru/issues/1711)) ([7ddd0cc](https://github.com/y3owk1n/neru/commit/7ddd0cc049ae0bf60c80cf14fde367fd410e7d03))
* **linux:** take the keyboard on X11 when a hotkey starts a mode ([#1710](https://github.com/y3owk1n/neru/issues/1710)) ([25cd4c0](https://github.com/y3owk1n/neru/commit/25cd4c0ab71de99f62a83956da0c65154f73d5f4))
* **windows:** keep punctuation hotkeys working while a non-Latin layout is active ([#1712](https://github.com/y3owk1n/neru/issues/1712)) ([dda2b2a](https://github.com/y3owk1n/neru/commit/dda2b2aba20e3e78f9ae14a5e2d78d1361ae895a))
* **windows:** post drag motion as relative deltas so WinUI text selects ([#1706](https://github.com/y3owk1n/neru/issues/1706)) ([5556bcf](https://github.com/y3owk1n/neru/commit/5556bcfb681eb8ff1607972ced631cc296c1c8cd))
* **windows:** run exec commands without a console window ([#1708](https://github.com/y3owk1n/neru/issues/1708)) ([324c051](https://github.com/y3owk1n/neru/commit/324c051bca3c9d637f2ac18dfac0f2f9681d93bc))

## [1.55.0](https://github.com/y3owk1n/neru/compare/v1.54.0...v1.55.0) (2026-09-21)


### Features

* **cli:** add ability to cycle `--strategy` and `--capture-scope` ([#1690](https://github.com/y3owk1n/neru/issues/1690)) ([8181c1d](https://github.com/y3owk1n/neru/commit/8181c1d1768d17cb33eb1c5fb6f27e9cfe83ddfa))
* **modes:** add bisect mode ([#1678](https://github.com/y3owk1n/neru/issues/1678)) ([e67045c](https://github.com/y3owk1n/neru/commit/e67045c75ac683d98b6d0d4bd757851441f7b494))
* **modes:** repeat a bisect cut with --count in one press ([#1682](https://github.com/y3owk1n/neru/issues/1682)) ([5dbfcee](https://github.com/y3owk1n/neru/commit/5dbfcee5977c37eecc42c988371791e779874c43))
* **modes:** support `--capture-screen` for grid and recursive grid ([#1686](https://github.com/y3owk1n/neru/issues/1686)) ([6576c70](https://github.com/y3owk1n/neru/commit/6576c70bd77837ebe3d9ec437e61a060a0730b92))
* **overlay:** scale label fonts down to fit their cells and badges ([#1692](https://github.com/y3owk1n/neru/issues/1692)) ([1f70879](https://github.com/y3owk1n/neru/commit/1f70879fb095143a5c450d707d7f9985f84c914c))


### Bug Fixes

* **config:** use arrow key for mouse move in bisect for consistency ([#1681](https://github.com/y3owk1n/neru/issues/1681)) ([7484b67](https://github.com/y3owk1n/neru/commit/7484b67dfeef774519c00503c04d327f9ae7daae))
* **darwin:** repair overlays pinned to one space after a fullscreen exit ([#1687](https://github.com/y3owk1n/neru/issues/1687)) ([c32e3dc](https://github.com/y3owk1n/neru/commit/c32e3dc4d6a6d52339eff3ee63ae83a5882d2c9b))
* **lifecycle:** make `neru stop` pause every mode, action and hotkey ([#1689](https://github.com/y3owk1n/neru/issues/1689)) ([570042a](https://github.com/y3owk1n/neru/commit/570042a21ff472c21e768abedc271ac766f8cb2a))
* **linux:** build on distros whose pipewire emits -fno-strict-overflow ([#1697](https://github.com/y3owk1n/neru/issues/1697)) ([22c3edc](https://github.com/y3owk1n/neru/commit/22c3edca4d2c72bce0a925e620354f348e40578d))
* **modes:** keep every monitor reachable when displays share a name ([#1676](https://github.com/y3owk1n/neru/issues/1676)) ([f7ccc96](https://github.com/y3owk1n/neru/commit/f7ccc96279eb6c62bf8e6dd570a6efe1c60c041a))
* **scroll:** release held modifiers around a Wayland scroll ([#1683](https://github.com/y3owk1n/neru/issues/1683)) ([437f35e](https://github.com/y3owk1n/neru/commit/437f35e8025cc83410d585702fbccf6697466a4c))
* **windows:** keep hints inside the focused window frame ([#1688](https://github.com/y3owk1n/neru/issues/1688)) ([1187d94](https://github.com/y3owk1n/neru/commit/1187d942169cd142f515d5bffd24a29093f13b61))

## [1.54.0](https://github.com/y3owk1n/neru/compare/v1.53.0...v1.54.0) (2026-09-13)


### Features

* **hints:** make the contour detector's thresholds configurable ([#1651](https://github.com/y3owk1n/neru/issues/1651)) ([c166699](https://github.com/y3owk1n/neru/commit/c16669967a410902cdd8015bd70bc59637ef2eaf))


### Bug Fixes

* **config:** reject NaN and infinite floats in every option ([#1652](https://github.com/y3owk1n/neru/issues/1652)) ([94a6a13](https://github.com/y3owk1n/neru/commit/94a6a13cc859dae369199dada3f25ada461dd7a3))
* **grid:** plan cell sizes in apparent units on scaled Windows and X11 displays ([#1658](https://github.com/y3owk1n/neru/issues/1658)) ([496313c](https://github.com/y3owk1n/neru/commit/496313cae69f4c26e699abb43d1e81f704034e48))
* **linux:** make a bare modifier tap reach the compositor while a mode is open ([#1666](https://github.com/y3owk1n/neru/issues/1666)) ([69f3dad](https://github.com/y3owk1n/neru/commit/69f3dad930ba02ed91c9b0e810d7152eaca48acb))
* **linux:** make a hotkey click on Wayland land where the cursor is, unmodified ([#1656](https://github.com/y3owk1n/neru/issues/1656)) ([2cb6a2a](https://github.com/y3owk1n/neru/commit/2cb6a2ad08f311093266d76f9df27912ff3f9d9e))
* **linux:** name mode chords with the activation modifier still held ([#1653](https://github.com/y3owk1n/neru/issues/1653)) ([e9a57cb](https://github.com/y3owk1n/neru/commit/e9a57cb47d55dddbb35eb8e2e74fd767d5895873))
* **overlay:** draw only hint labels and badges bold on Windows and Linux ([#1657](https://github.com/y3owk1n/neru/issues/1657)) ([c976d44](https://github.com/y3owk1n/neru/commit/c976d4415fc436efd0601c744817b9507e5a8bdf))
* **overlay:** identify the overlay window as `neru-overlay` on every platform ([#1661](https://github.com/y3owk1n/neru/issues/1661)) ([995800b](https://github.com/y3owk1n/neru/commit/995800b394729fced0e1c5c83574606d8265b847))
* **windows:** keep idle overlays responsive ([#1648](https://github.com/y3owk1n/neru/issues/1648)) ([33f4997](https://github.com/y3owk1n/neru/commit/33f49979730419f98918cc76344d7ce11ea1fbc1))
* **windows:** post drag motion so a held click selects and drags across a warp ([#1664](https://github.com/y3owk1n/neru/issues/1664)) ([fb832ed](https://github.com/y3owk1n/neru/commit/fb832ede815bf116df73afeaec0b3a6b881c0948))
* **windows:** scale overlay fonts and geometry to the monitor's DPI ([#1655](https://github.com/y3owk1n/neru/issues/1655)) ([6132dd8](https://github.com/y3owk1n/neru/commit/6132dd80545b2868ad15d0ff84e5db64a7c66e23))
* **windows:** use Direct2D for the overlay instead of silently falling back to GDI ([#1660](https://github.com/y3owk1n/neru/issues/1660)) ([2695e17](https://github.com/y3owk1n/neru/commit/2695e17f69b310b42df811c13b63c870075bf917))

## [1.53.0](https://github.com/y3owk1n/neru/compare/v1.52.0...v1.53.0) (2026-09-08)


### Features

* **hotkeys:** glide the cursor smoothly while a relative-move key is held ([#1626](https://github.com/y3owk1n/neru/issues/1626)) ([89b6f1c](https://github.com/y3owk1n/neru/commit/89b6f1c195c35f7f748d125a5ffe3d597040ee1e))
* **hotkeys:** repeat a held global hotkey on Linux and Windows ([#1621](https://github.com/y3owk1n/neru/issues/1621)) ([19b40a3](https://github.com/y3owk1n/neru/commit/19b40a32d94a5899ee976fefc742cea27ae414c8))
* **install:** install, update and remove Neru with one curl or irm command ([#1630](https://github.com/y3owk1n/neru/issues/1630)) ([30fc7f5](https://github.com/y3owk1n/neru/commit/30fc7f5c3d2212bec023f0f03e8fa86c3741a0e6))
* **linux:** make Wayland mode activation instant with a lifetime keyboard proxy ([#1600](https://github.com/y3owk1n/neru/issues/1600)) ([52fa240](https://github.com/y3owk1n/neru/commit/52fa24021162d4d4fe99a3e712765d3c920013ed))
* **linux:** support cosmic desktop ([#1636](https://github.com/y3owk1n/neru/issues/1636)) ([f65d3a4](https://github.com/y3owk1n/neru/commit/f65d3a46ecce7e04a1c90d02e3acea2bbf95d0ab))
* **linux:** support gnome wayland ([#1638](https://github.com/y3owk1n/neru/issues/1638)) ([7e3290b](https://github.com/y3owk1n/neru/commit/7e3290b14fdd2fb3538a888b4c8a38ae6cee028e))
* **modes:** add support for user declared custom mode ([#1629](https://github.com/y3owk1n/neru/issues/1629)) ([3a3ee0e](https://github.com/y3owk1n/neru/commit/3a3ee0e70d2140b64890a317c55ab65b630a23d0))


### Bug Fixes

* **cli:** open the docs on Windows, where the tray already knows how ([#1620](https://github.com/y3owk1n/neru/issues/1620)) ([16a3c90](https://github.com/y3owk1n/neru/commit/16a3c9085e1c497ea690c0843db9902fcb07a64e))
* **hints:** ask for screen-capture consent before the contour strategy runs ([#1596](https://github.com/y3owk1n/neru/issues/1596)) ([71d1b34](https://github.com/y3owk1n/neru/commit/71d1b34fee6de79eb5290eccc8947a674557f634))
* **hotkeys:** bind Delete to the backspace key on Linux, as on macOS and Windows ([#1624](https://github.com/y3owk1n/neru/issues/1624)) ([2cbe3ce](https://github.com/y3owk1n/neru/commit/2cbe3ce53380c6f893fc56bfc908177e5526aa1b))
* **install:** keep the PowerShell window open and respect the execution policy ([#1631](https://github.com/y3owk1n/neru/issues/1631)) ([ed79130](https://github.com/y3owk1n/neru/commit/ed791308f40a6e284eccb2e5441ecdecad80fe57))
* **install:** notice Nix launch agents and clean up the old installer's systemd unit ([#1632](https://github.com/y3owk1n/neru/issues/1632)) ([212a7d1](https://github.com/y3owk1n/neru/commit/212a7d171afd017b63cb63bbc6e8f1663e5d6784))
* **linux:** capture Bluetooth keyboards that expose a volume axis ([#1633](https://github.com/y3owk1n/neru/issues/1633)) ([90f1447](https://github.com/y3owk1n/neru/commit/90f14471242f4b9037cddd7d73d6b66debd99929))
* **linux:** keep the kde focused window current after the tray closes the bus ([#1642](https://github.com/y3owk1n/neru/issues/1642)) ([e092e6d](https://github.com/y3owk1n/neru/commit/e092e6ded72214631c333e4ac4f6d2fcffdd88e9))
* **linux:** keep the Wayland keyboard alive when a remapper grabs Neru's proxy or starts after it ([#1604](https://github.com/y3owk1n/neru/issues/1604)) ([1e8e7da](https://github.com/y3owk1n/neru/commit/1e8e7da995c17772634b08f9a123d3452be4e25a))
* **linux:** keep Wayland hotkeys working with a key remapper across its restarts ([#1602](https://github.com/y3owk1n/neru/issues/1602)) ([cffb996](https://github.com/y3owk1n/neru/commit/cffb99652a10ddcaa27c3c20a123d6e80cf7487a))
* **linux:** name keys by the character they type so Shift+Tab and PageUp bindings fire ([#1599](https://github.com/y3owk1n/neru/issues/1599)) ([1516fb7](https://github.com/y3owk1n/neru/commit/1516fb79754a68d3b4e7c8f5c410ac3386202be0))
* **linux:** pick the x11-focused window for hints instead of a chromium frame ([#1645](https://github.com/y3owk1n/neru/issues/1645)) ([3029791](https://github.com/y3owk1n/neru/commit/3029791bda8e0012e7363cb5634fb39fe9e5ed03))
* **linux:** place KDE screen-capture streams that carry no position ([#1635](https://github.com/y3owk1n/neru/issues/1635)) ([66f2f45](https://github.com/y3owk1n/neru/commit/66f2f45eb4885142e22f9bc0a9d244a45b87a4e5))
* **linux:** recognize labwc and the wlroots desktop tag ([#1637](https://github.com/y3owk1n/neru/issues/1637)) ([61844b7](https://github.com/y3owk1n/neru/commit/61844b78fb813e0c890091cffac3966d262887e7))
* **linux:** release forwarded keys on the proxy keyboard when it fails open ([#1619](https://github.com/y3owk1n/neru/issues/1619)) ([00715b3](https://github.com/y3owk1n/neru/commit/00715b38a6f71d5dcd6d9cb3e2f1ab4ec3d9973b))
* **linux:** round a scroll to the nearest notch instead of truncating it ([#1618](https://github.com/y3owk1n/neru/issues/1618)) ([ad4dc5c](https://github.com/y3owk1n/neru/commit/ad4dc5cb67bda4df9d51a10373f28ebf08927436))
* **linux:** stop a mod hotkey chord opening the desktop launcher on Wayland ([#1634](https://github.com/y3owk1n/neru/issues/1634)) ([cdc0a1e](https://github.com/y3owk1n/neru/commit/cdc0a1eab2721bd784e0120cb52cb64a6fcb450e))
* **linux:** stop a modifier sticking after a Wayland mode launched from a compositor binding ([#1603](https://github.com/y3owk1n/neru/issues/1603)) ([7831a5b](https://github.com/y3owk1n/neru/commit/7831a5bb1d6bc99f2635b834069fffba61904761))
* **linux:** track windows already open when neru starts on wlroots ([#1643](https://github.com/y3owk1n/neru/issues/1643)) ([88463d4](https://github.com/y3owk1n/neru/commit/88463d45657202f076cb02449686f0f44ae91109))
* **linux:** warn once when passthrough_unbounded_keys is set on the X11 backend ([#1625](https://github.com/y3owk1n/neru/issues/1625)) ([4e6659f](https://github.com/y3owk1n/neru/commit/4e6659f58f1126ef5f85b20eaa4cfef9dbb6b4e8))
* **modes:** click where a held-key glide left the cursor, not on the grid selection ([#1627](https://github.com/y3owk1n/neru/issues/1627)) ([3655957](https://github.com/y3owk1n/neru/commit/3655957dd1cdf70ee74c392361fae1ea68f0567f))
* **scroll:** apply a sticky modifier to scroll actions ([#1615](https://github.com/y3owk1n/neru/issues/1615)) ([2eb92ff](https://github.com/y3owk1n/neru/commit/2eb92ffa693e109f57a90dcb809fbedd6446e7e0))
* **windows:** carry the action's modifiers on injected clicks and drags ([#1614](https://github.com/y3owk1n/neru/issues/1614)) ([c331fa2](https://github.com/y3owk1n/neru/commit/c331fa29cf96ed755c90e07084961d23f326f201))
* **windows:** dispatch keys off the low-level hook thread, as the other taps do ([#1617](https://github.com/y3owk1n/neru/issues/1617)) ([f151a66](https://github.com/y3owk1n/neru/commit/f151a66d43adb84b15110ce2063027cc1bb93d64))
* **windows:** keep a stopped keyboard hook's WM_QUIT off other message pumps ([#1598](https://github.com/y3owk1n/neru/issues/1598)) ([73730a9](https://github.com/y3owk1n/neru/commit/73730a967f2bf05e3f569aed9fff579664d418e6))
* **windows:** stop the grid cells reappearing behind an open subgrid ([#1622](https://github.com/y3owk1n/neru/issues/1622)) ([4c8268c](https://github.com/y3owk1n/neru/commit/4c8268c5408d5157a7c81c4bfe0c698ee8065137))

## [1.52.0](https://github.com/y3owk1n/neru/compare/v1.51.0...v1.52.0) (2026-09-04)


### Features

* **grid:** allow bounded coarse selection labels ([#1537](https://github.com/y3owk1n/neru/issues/1537)) ([ed456c4](https://github.com/y3owk1n/neru/commit/ed456c4dca166fc3ab24f0e7d7f363ecf33ccfdb))
* **hints:** add wl-kbptr contour-based hint strategy on Linux ([#1543](https://github.com/y3owk1n/neru/issues/1543)) ([c3aaea9](https://github.com/y3owk1n/neru/commit/c3aaea989d2c800e0cfa5791e9b2e6358a51c70a))
* **hints:** bring the contour strategy to macOS with a capture scope ([#1550](https://github.com/y3owk1n/neru/issues/1550)) ([3509ed3](https://github.com/y3owk1n/neru/commit/3509ed30d57b2836dc89bb24625242f19c38710a))
* **windows:** capture the screen with BitBlt so the contour strategy works ([#1575](https://github.com/y3owk1n/neru/issues/1575)) ([52bcf64](https://github.com/y3owk1n/neru/commit/52bcf642c4786ec318d27b72ecffd3938d0716d7))
* **windows:** draw the virtual-pointer indicator in grid mode ([#1581](https://github.com/y3owk1n/neru/issues/1581)) ([3a1f787](https://github.com/y3owk1n/neru/commit/3a1f787d1ca67d2f10056a07cc8141ba4ac75959))
* **windows:** grid and recursive-grid transition animation ([#1583](https://github.com/y3owk1n/neru/issues/1583)) ([97587e4](https://github.com/y3owk1n/neru/commit/97587e4a5df232d7866565263d5446fa30d66286))
* **windows:** horizontal scroll injection ([#1578](https://github.com/y3owk1n/neru/issues/1578)) ([bed6ccf](https://github.com/y3owk1n/neru/commit/bed6ccf2fcf39e73e8d396350cfe47454a1d75aa))
* **windows:** key feed via SendInput ([#1594](https://github.com/y3owk1n/neru/issues/1594)) ([ceada7a](https://github.com/y3owk1n/neru/commit/ceada7adbe4f1a61bfdabb44e35419202ce430a6))
* **windows:** modifier passthrough and PostModifierEvent ([#1579](https://github.com/y3owk1n/neru/issues/1579)) ([8ce1292](https://github.com/y3owk1n/neru/commit/8ce1292e9e2a797bef94052991a8c881f3946e4c))
* **windows:** monitor_select mode ([#1580](https://github.com/y3owk1n/neru/issues/1580)) ([2bd90d7](https://github.com/y3owk1n/neru/commit/2bd90d711dd80577a019345898be202ee9dba3a1))
* **windows:** native notifications via tray balloon tips ([#1586](https://github.com/y3owk1n/neru/issues/1586)) ([623c0cd](https://github.com/y3owk1n/neru/commit/623c0cd1e2ea59d32ab50b6b68e76d61ab082c9d))
* **windows:** neru services via Task Scheduler ([#1587](https://github.com/y3owk1n/neru/issues/1587)) ([d396055](https://github.com/y3owk1n/neru/commit/d3960559b51634fd191f12472d999b7c01fe5759))
* **windows:** publish display changes as screen-parameter events ([#1573](https://github.com/y3owk1n/neru/issues/1573)) ([77a203b](https://github.com/y3owk1n/neru/commit/77a203b8c5f5fd84ff5443681f22c567158f2886))
* **windows:** publish foreground-window changes through the app watcher ([#1572](https://github.com/y3owk1n/neru/issues/1572)) ([fd20eb4](https://github.com/y3owk1n/neru/commit/fd20eb40eac448c1742b61342aa327f94ec33cfa))
* **windows:** resolve font families against installed fonts ([#1588](https://github.com/y3owk1n/neru/issues/1588)) ([fc89ada](https://github.com/y3owk1n/neru/commit/fc89adaa097f143726ae1afbbab0183530ce02b9))
* **windows:** smooth cursor animation, including relative moves ([#1584](https://github.com/y3owk1n/neru/issues/1584)) ([39309dc](https://github.com/y3owk1n/neru/commit/39309dcb43b56ec3c0a0f9204e56c31fbb39300e))
* **windows:** smooth scroll animation ([#1585](https://github.com/y3owk1n/neru/issues/1585)) ([110d22b](https://github.com/y3owk1n/neru/commit/110d22b8db7eb585481b4bff6fb8beefd8827b84))
* **windows:** verify the named-pipe server owner before connecting ([#1589](https://github.com/y3owk1n/neru/issues/1589)) ([9a3987b](https://github.com/y3owk1n/neru/commit/9a3987bf4e63dc3dfb3a57d2bf65f6ecfaea183d))
* **windows:** vision strategy via Windows.Media.Ocr ([#1576](https://github.com/y3owk1n/neru/issues/1576)) ([47bdcf8](https://github.com/y3owk1n/neru/commit/47bdcf856fe2a68233735377ee21432a07c48cc1))
* **windows:** walk the full UIA tree with a cached FindAll ([#1577](https://github.com/y3owk1n/neru/issues/1577)) ([320448d](https://github.com/y3owk1n/neru/commit/320448dbd85b83e01d320d0e515aeb9ecccd866d))


### Bug Fixes

* **app:** guard observer hooks against a config reload racing startup ([#1590](https://github.com/y3owk1n/neru/issues/1590)) ([7ba7e26](https://github.com/y3owk1n/neru/commit/7ba7e26cf26b18f638989abc7747d8aec20a6ecb))
* **cli:** present the Linux and Windows startup notice as beta status ([#1595](https://github.com/y3owk1n/neru/issues/1595)) ([6518697](https://github.com/y3owk1n/neru/commit/65186971430a9dcd54efda6999c170601962ede4))
* **linux:** make modified scroll work on hyprland ([#1474](https://github.com/y3owk1n/neru/issues/1474)) ([5792e25](https://github.com/y3owk1n/neru/commit/5792e251db0ce9ff54af09ecaa862195ad9fcdf9))
* **linux:** report when scrolling falls back from uinput on wayland ([#1570](https://github.com/y3owk1n/neru/issues/1570)) ([2199826](https://github.com/y3owk1n/neru/commit/219982663352bfc6a9105cfd2263205a0c81db42))
* **linux:** stop wayland scroll sending a second, reversed notch per press ([#1571](https://github.com/y3owk1n/neru/issues/1571)) ([8df1c41](https://github.com/y3owk1n/neru/commit/8df1c41c03bb196218ba8bebe14f80a096151abe))
* **windows:** keep sticky modifiers out of global hotkey matching ([#1591](https://github.com/y3owk1n/neru/issues/1591)) ([945bf4b](https://github.com/y3owk1n/neru/commit/945bf4b70e1df03fd0b6c43ebd29252a924de3b9))
* **windows:** prevent overlay flashes when reopening ([#1545](https://github.com/y3owk1n/neru/issues/1545)) ([2611b0f](https://github.com/y3owk1n/neru/commit/2611b0f67399718a78ef6dd5c805bae0873eb70d))


### Performance Improvements

* **windows:** draw the overlay through DirectComposition and Direct2D ([#1582](https://github.com/y3owk1n/neru/issues/1582)) ([3fcb25e](https://github.com/y3owk1n/neru/commit/3fcb25e0af5d9b397cb1036aa778df393fe37b78))

## [1.51.0](https://github.com/y3owk1n/neru/compare/v1.50.0...v1.51.0) (2026-08-14)


### Features

* **cli:** refuse mode command arguments that were accepted and ignored ([#1200](https://github.com/y3owk1n/neru/issues/1200)) ([17f304e](https://github.com/y3owk1n/neru/commit/17f304eb5377edf68a9e4d9de71ae34a3baa23b4))
* **config:** catch a mistyped mode flag in a binding when the config loads ([#1201](https://github.com/y3owk1n/neru/issues/1201)) ([9bce87c](https://github.com/y3owk1n/neru/commit/9bce87ce5f13a74e074ca1b0d0cd626fe8982a0c))
* **config:** declare per-platform support for every option, flag and action ([#1470](https://github.com/y3owk1n/neru/issues/1470)) ([c943b1b](https://github.com/y3owk1n/neru/commit/c943b1ba7696ae9c646bcc9432cad7b167a98422))
* **config:** let hotkey bindings use the Insert key ([#1390](https://github.com/y3owk1n/neru/issues/1390)) ([6d144e2](https://github.com/y3owk1n/neru/commit/6d144e2f59563afa08e4a4704ab99c2e6c11638b))
* **hints:** make --debug a read-only probe command of its own ([#1197](https://github.com/y3owk1n/neru/issues/1197)) ([5db952f](https://github.com/y3owk1n/neru/commit/5db952f56be006ee6902ead7f14364fb7fe8c9d3))
* **linux:** animate smooth scroll on every backend ([#1473](https://github.com/y3owk1n/neru/issues/1473)) ([eb6d00a](https://github.com/y3owk1n/neru/commit/eb6d00a7d5864d7f1d356d78d69cec2b04b291f7))
* **linux:** capture the screen on KDE through the desktop portal ([#1501](https://github.com/y3owk1n/neru/issues/1501)) ([b9b3265](https://github.com/y3owk1n/neru/commit/b9b3265a8cb2a8bc514dbad190f1492827b5c84b))
* **linux:** capture the screen on X11 and wlroots compositors ([#1477](https://github.com/y3owk1n/neru/issues/1477)) ([9ed69c4](https://github.com/y3owk1n/neru/commit/9ed69c4e20a5a21fd388cfb5ad25e195ea0cd35a))
* **linux:** draw the hint search input badge on every overlay backend ([#1476](https://github.com/y3owk1n/neru/issues/1476)) ([b85744d](https://github.com/y3owk1n/neru/commit/b85744d632d14c0d553df3b9f66fe897af7e3117))
* **linux:** draw the virtual-pointer indicator in grid mode ([#1488](https://github.com/y3owk1n/neru/issues/1488)) ([09292c8](https://github.com/y3owk1n/neru/commit/09292c8d60fec8ba3edde152511ad82d76f1e84d))
* **linux:** manage the daemon as a systemd user unit ([#1472](https://github.com/y3owk1n/neru/issues/1472)) ([ad4be0b](https://github.com/y3owk1n/neru/commit/ad4be0b67ae742f5945a05fca05a087e4128f433))
* **linux:** recognise on-screen text for the vision hint strategy ([#1480](https://github.com/y3owk1n/neru/issues/1480)) ([54782e3](https://github.com/y3owk1n/neru/commit/54782e3110013c61f33fe9bb1783a7bf238d2c89))
* **linux:** show a paused tray icon and announce a no-CGO build ([#1494](https://github.com/y3owk1n/neru/issues/1494)) ([f19319d](https://github.com/y3owk1n/neru/commit/f19319dbf9f3cf81bad9024c8ae329f846c8cd74))
* **linux:** show notifications and alerts through freedesktop D-Bus ([#1471](https://github.com/y3owk1n/neru/issues/1471)) ([134ad2d](https://github.com/y3owk1n/neru/commit/134ad2de4a7d81c3043464a3fd26c278241f218f))
* **modes:** refuse mode flags that were accepted and then ignored ([#1198](https://github.com/y3owk1n/neru/issues/1198)) ([1a3d9c0](https://github.com/y3owk1n/neru/commit/1a3d9c0cd3774c87db380154327b67e24798d346))
* **nix:** add services.neru.settings TOML configuration support ([#1332](https://github.com/y3owk1n/neru/issues/1332)) ([4bc637e](https://github.com/y3owk1n/neru/commit/4bc637e770251276cf1894ee5638d30fb4c67074))
* **scroll:** honor --modifier on scroll actions ([#1449](https://github.com/y3owk1n/neru/issues/1449)) ([5f01bb2](https://github.com/y3owk1n/neru/commit/5f01bb28cc294d7380124d97dfbca5b9581dd58b))
* **smooth_cursor:** animate relative cursor moves on Linux ([#1183](https://github.com/y3owk1n/neru/issues/1183)) ([cb00d07](https://github.com/y3owk1n/neru/commit/cb00d079a402fdbbb4a67563502987bbdf21d98a))
* **smooth_cursor:** animate relative cursor moves with a fixed per-move duration ([#1179](https://github.com/y3owk1n/neru/issues/1179)) ([471235a](https://github.com/y3owk1n/neru/commit/471235a628da983756d38ce39c5f25253cf45b80))
* **windows:** draw the recursive-grid sub-key preview the way Linux and macOS do ([#1369](https://github.com/y3owk1n/neru/issues/1369)) ([8120f05](https://github.com/y3owk1n/neru/commit/8120f05a468a59ecad6149c58e119ac8e59dcb63))


### Bug Fixes

* **accessibility:** stop priming from opening status-bar menus ([#1307](https://github.com/y3owk1n/neru/issues/1307)) ([c8cee2f](https://github.com/y3owk1n/neru/commit/c8cee2fddb3ed61c89cf3f236f4d1ff08e6d10fb))
* **app:** notice the first application switch after the daemon starts ([#1355](https://github.com/y3owk1n/neru/issues/1355)) ([4506c3c](https://github.com/y3owk1n/neru/commit/4506c3ced9ebeb84a4d8d04d6568845eba51f5eb))
* **app:** release the overlay after the event tap on shutdown ([#1516](https://github.com/y3owk1n/neru/issues/1516)) ([55019b8](https://github.com/y3owk1n/neru/commit/55019b81af33cd34617dd28404544fa80ad0b5aa))
* **cli:** open docs on Linux ([#1467](https://github.com/y3owk1n/neru/issues/1467)) ([83cfeb6](https://github.com/y3owk1n/neru/commit/83cfeb65d490dd0610f931fc0baea5d08bff8adb))
* **cli:** point --role examples in help and docs at role spellings that resolve ([#1381](https://github.com/y3owk1n/neru/issues/1381)) ([04f214e](https://github.com/y3owk1n/neru/commit/04f214e84bfb4c0876617ea072514dd2267474f8))
* close the log file even when shutdown cannot flush the logger ([#1397](https://github.com/y3owk1n/neru/issues/1397)) ([4bed76b](https://github.com/y3owk1n/neru/commit/4bed76be22e6106b5964ba656d9bf2b5cef0331e))
* **config:** keep the grid labelled from the characters it is built with ([#1264](https://github.com/y3owk1n/neru/issues/1264)) ([3950c8a](https://github.com/y3owk1n/neru/commit/3950c8aefc2be7ffccb12378b106f65996667684))
* **config:** name the application whose clickable role is rejected ([#1387](https://github.com/y3owk1n/neru/issues/1387)) ([1cdea36](https://github.com/y3owk1n/neru/commit/1cdea36930c9a1d8fd1d23dd1fbde3c4e5b4d0b0))
* **config:** reload the grid without racing a mode activation ([#1284](https://github.com/y3owk1n/neru/issues/1284)) ([bab09a2](https://github.com/y3owk1n/neru/commit/bab09a2e2384f0012bb4cd2668d3080b1e121cc8))
* **config:** report a grid label set that leaves cells unreachable ([#1280](https://github.com/y3owk1n/neru/issues/1280)) ([339ae1f](https://github.com/y3owk1n/neru/commit/339ae1fb63ec4ac241326dcd92258cdf29c45c29))
* **config:** report an inert held-repeat acceleration setting in config validate ([#1260](https://github.com/y3owk1n/neru/issues/1260)) ([530981e](https://github.com/y3owk1n/neru/commit/530981e1d55e3bcbfeeca1e699999d9ad4c07115))
* **config:** report every faulty grid label in one validate run ([#1285](https://github.com/y3owk1n/neru/issues/1285)) ([dfdb0c8](https://github.com/y3owk1n/neru/commit/dfdb0c8d47093b0186c113b753355d4fb0219fa2))
* **config:** update derived values when config set changes their source ([#1274](https://github.com/y3owk1n/neru/issues/1274)) ([76e444d](https://github.com/y3owk1n/neru/commit/76e444d8cf6954267f93226e0c07d89e5ae2ef42))
* **config:** warn when a clickable role draws nothing on this platform ([#1383](https://github.com/y3owk1n/neru/issues/1383)) ([33646b1](https://github.com/y3owk1n/neru/commit/33646b1e0951c63417f525f35d64f48a98cbe16b))
* **darwin:** build on Apple clang 15 ([#1306](https://github.com/y3owk1n/neru/issues/1306)) ([5dcf384](https://github.com/y3owk1n/neru/commit/5dcf384d7a0145df0acde5b13b5b733ee23c95a7))
* **darwin:** repair overlays the WindowServer silently pins to one Space ([#1181](https://github.com/y3owk1n/neru/issues/1181)) ([3129f3a](https://github.com/y3owk1n/neru/commit/3129f3a27004222b096e233acaf17ddc79ce8fb9))
* **darwin:** stop an unmodified scroll inheriting held modifiers ([#1450](https://github.com/y3owk1n/neru/issues/1450)) ([1458502](https://github.com/y3owk1n/neru/commit/145850216c87998a762dbd35a5f4df71361c2a9a))
* **darwin:** stop macOS actions firing at a point the cursor has left ([#1420](https://github.com/y3owk1n/neru/issues/1420)) ([40f3643](https://github.com/y3owk1n/neru/commit/40f36436b99900290e885ac9468a95432f97253f))
* **eventtap:** apply per-app hotkey overrides after switching apps mid-mode ([#1273](https://github.com/y3owk1n/neru/issues/1273)) ([17a34a9](https://github.com/y3owk1n/neru/commit/17a34a9b02454f5cf43c5beb160a1b7d039a1592))
* **eventtap:** make numpad Enter match Return bindings on macOS and stop numpad Clear firing delete ([#1377](https://github.com/y3owk1n/neru/issues/1377)) ([aba948d](https://github.com/y3owk1n/neru/commit/aba948d6ca4786febd6ea2f97aea4b1731371769))
* **eventtap:** make PageUp, PageDown, Home and End work on X11 and Windows ([#1382](https://github.com/y3owk1n/neru/issues/1382)) ([cb29a03](https://github.com/y3owk1n/neru/commit/cb29a03bb71a0048d165e6045dbfd27e0794d8c1))
* **eventtap:** make the Insert key work on X11 and on Windows ([#1403](https://github.com/y3owk1n/neru/issues/1403)) ([0e3b536](https://github.com/y3owk1n/neru/commit/0e3b536b5494bdf1c3034adfaf84fcd83fe05200))
* **eventtap:** make the keypad navigation keys work on X11 with NumLock off ([#1395](https://github.com/y3owk1n/neru/issues/1395)) ([e028db3](https://github.com/y3owk1n/neru/commit/e028db3acc6d6a388ceb548602a29ed171f4b2d3))
* **eventtap:** make the keypad work on Linux when the keyboard layout cannot be read ([#1400](https://github.com/y3owk1n/neru/issues/1400)) ([d92ddc1](https://github.com/y3owk1n/neru/commit/d92ddc1d2a67d61655398b6a3d4fd24f1feb7484))
* **eventtap:** stop the daemon hanging on quit during an app switch ([#1514](https://github.com/y3owk1n/neru/issues/1514)) ([9a835e1](https://github.com/y3owk1n/neru/commit/9a835e139babed7763ac7101166f6be0af2362b6))
* **grid:** draw the subgrid with the keys it accepts ([#1275](https://github.com/y3owk1n/neru/issues/1275)) ([16564ea](https://github.com/y3owk1n/neru/commit/16564eab743ff095335df19d083e28effe03ec18))
* **grid:** drop o from the alphabet a misconfigured grid falls back to ([#1282](https://github.com/y3owk1n/neru/issues/1282)) ([ccfc21c](https://github.com/y3owk1n/neru/commit/ccfc21cd2fd596c45598ade313d6a46f16d7526c))
* **grid:** stop a repeated character drawing cells nothing can select ([#1283](https://github.com/y3owk1n/neru/issues/1283)) ([247c5c1](https://github.com/y3owk1n/neru/commit/247c5c1a6d7348f953f012dd05f83609876c9c8d))
* **hints:** make search_field and switch produce hints on macOS ([#1378](https://github.com/y3owk1n/neru/issues/1378)) ([43b664a](https://github.com/y3owk1n/neru/commit/43b664ad44025436802e0103b9d6e1fd4a4994ed))
* **hints:** restore --debug printing elements instead of drawing hints ([#1196](https://github.com/y3owk1n/neru/issues/1196)) ([c9bae53](https://github.com/y3owk1n/neru/commit/c9bae5358762e4521edc929ae90df372dc5d4e54))
* **hints:** stop a hung app blocking the keyboard when a display changes ([#1248](https://github.com/y3owk1n/neru/issues/1248)) ([e6ff491](https://github.com/y3owk1n/neru/commit/e6ff491f56043dbff23b2b6960f2b46cc3a48933))
* **hotkeys:** keep global hotkeys working while a mode is active ([#1520](https://github.com/y3owk1n/neru/issues/1520)) ([b910e19](https://github.com/y3owk1n/neru/commit/b910e19c8608b34c8eebd834e4ca4f9ab8b6cdd4))
* **ipc:** scope the IPC endpoint to the user running the daemon ([#1524](https://github.com/y3owk1n/neru/issues/1524)) ([8075782](https://github.com/y3owk1n/neru/commit/80757825b65be69195e6e6f946548725159e3db7))
* **linux:** fall back to the generic font when the configured family is not installed ([#1340](https://github.com/y3owk1n/neru/issues/1340)) ([7fcdc3e](https://github.com/y3owk1n/neru/commit/7fcdc3e54934aaa4b2a5bd262626da068da5ec03))
* **linux:** follow the physical mouse when selecting the active monitor on Hyprland ([#1447](https://github.com/y3owk1n/neru/issues/1447)) ([7b0fc43](https://github.com/y3owk1n/neru/commit/7b0fc43fe8326e47f73d7e230b80fffd86ee373c))
* **linux:** honour the corner radius on hint boundaries and recursive-grid labels ([#1357](https://github.com/y3owk1n/neru/issues/1357)) ([c067d44](https://github.com/y3owk1n/neru/commit/c067d4488c41982b823c041212cafeac625a0695))
* **linux:** keep the KDE remote desktop grant across daemon restarts ([#1485](https://github.com/y3owk1n/neru/issues/1485)) ([f3a0d37](https://github.com/y3owk1n/neru/commit/f3a0d37b939ac27932edaf20f2f3024b751660d8))
* **linux:** let X11 global hotkeys use Backspace ([#1401](https://github.com/y3owk1n/neru/issues/1401)) ([3581735](https://github.com/y3owk1n/neru/commit/3581735465a7fa64f8a81262ecb8b4e418b2f842))
* **linux:** let X11 global hotkeys use PageUp, PageDown, Home and End ([#1394](https://github.com/y3owk1n/neru/issues/1394)) ([71712a3](https://github.com/y3owk1n/neru/commit/71712a3fa593a7d6fd85a4a69e04a477fd756a19))
* **linux:** report a hint placement the overlay cannot draw ([#1331](https://github.com/y3owk1n/neru/issues/1331)) ([b1afe4b](https://github.com/y3owk1n/neru/commit/b1afe4bcff5618982393df41093e30c7a7d66c56))
* **linux:** report focused-window bounds on KWin instead of the active screen ([#1489](https://github.com/y3owk1n/neru/issues/1489)) ([600d5d5](https://github.com/y3owk1n/neru/commit/600d5d5b25b50eae672106df78340ff7e16a6f84))
* **linux:** report the display server neru is actually driving ([#1435](https://github.com/y3owk1n/neru/issues/1435)) ([097899b](https://github.com/y3owk1n/neru/commit/097899b7adcf6283c3aa561e3fc288961cdc0acc))
* **linux:** report the notification backend KDE actually has ([#1505](https://github.com/y3owk1n/neru/issues/1505)) ([8a7bf05](https://github.com/y3owk1n/neru/commit/8a7bf0511db42f125ec14555d780367e51c0b9b2))
* **linux:** report when a no-cgo build cannot run Wayland global hotkeys ([#1432](https://github.com/y3owk1n/neru/issues/1432)) ([f1b6640](https://github.com/y3owk1n/neru/commit/f1b66404ff9b806eb66e4efcea6bba899d8e5777))
* **linux:** report where the focused window is now on KDE, not where it was ([#1521](https://github.com/y3owk1n/neru/issues/1521)) ([9d98e5f](https://github.com/y3owk1n/neru/commit/9d98e5fbe1d464fd7cd8126c3aeb5734681b8ead))
* **linux:** show the subgrid instead of a stale frame when a cell is picked ([#1507](https://github.com/y3owk1n/neru/issues/1507)) ([65bec87](https://github.com/y3owk1n/neru/commit/65bec8714bf378cb1ed5b559916fd05efd3ee731))
* **linux:** stop a modifier Neru injects on X11 latching as a sticky modifier ([#1504](https://github.com/y3owk1n/neru/issues/1504)) ([a174f1e](https://github.com/y3owk1n/neru/commit/a174f1e0d636125c8fb697c9a0ac990c3bd2ac8c))
* **linux:** stop an X11 click carrying modifiers the user is physically holding ([#1503](https://github.com/y3owk1n/neru/issues/1503)) ([de52958](https://github.com/y3owk1n/neru/commit/de52958462444d6edff40f6c30844880b50cdf11))
* **linux:** stop an X11 scroll carrying modifiers the user is physically holding ([#1481](https://github.com/y3owk1n/neru/issues/1481)) ([b6c2942](https://github.com/y3owk1n/neru/commit/b6c2942b34859eb3dee6bb4d44ee036233d98732))
* **linux:** stop hint offsets from installing a KWin script on X11 ([#1437](https://github.com/y3owk1n/neru/issues/1437)) ([922986b](https://github.com/y3owk1n/neru/commit/922986ba9d82a2a41e6939c75fb2f7ef792444d7))
* **linux:** stop reporting a hint search input the overlay never draws ([#1354](https://github.com/y3owk1n/neru/issues/1354)) ([10efe0f](https://github.com/y3owk1n/neru/commit/10efe0f2a9450cdc2a6b1c675a9e2118a77deb25))
* **linux:** stop reporting a window with no pid as a failed X11 query ([#1513](https://github.com/y3owk1n/neru/issues/1513)) ([c34e3cd](https://github.com/y3owk1n/neru/commit/c34e3cd252a3e597109aa3c52e21c0842e32e2c2))
* **linux:** stop the grid cells reappearing behind an open subgrid ([#1509](https://github.com/y3owk1n/neru/issues/1509)) ([c225a0d](https://github.com/y3owk1n/neru/commit/c225a0d024379b4058b1a6028c640cb00bbe17c2))
* **linux:** stop X11 hotkeys and the KDE geometry helper from sharing what they should not ([#1527](https://github.com/y3owk1n/neru/issues/1527)) ([c20a10b](https://github.com/y3owk1n/neru/commit/c20a10b6c2024ed4c7e94e64dfc23dde6000fe99))
* **linux:** tell a failed compositor query apart from an unfocused desktop ([#1512](https://github.com/y3owk1n/neru/issues/1512)) ([2f2f435](https://github.com/y3owk1n/neru/commit/2f2f435c0a1b6c71cc5e4f79342cc007a8ca3d88))
* **linux:** tell an unfocused X11 desktop apart from a failed active-window query ([#1499](https://github.com/y3owk1n/neru/issues/1499)) ([6c6f76d](https://github.com/y3owk1n/neru/commit/6c6f76d19d3643330a22ab611876cc76199259c4))
* **logging:** keep the daemon log per-user and out of its own content ([#1523](https://github.com/y3owk1n/neru/issues/1523)) ([a919ca7](https://github.com/y3owk1n/neru/commit/a919ca7bc6d9f4e3464ee78f24ae6fd9deccd71b))
* make a held scroll key travel as far as the same number of presses ([#1498](https://github.com/y3owk1n/neru/issues/1498)) ([1242da8](https://github.com/y3owk1n/neru/commit/1242da8a99170d232888ea6e6f3dbe0870443247))
* **modes:** keep a wedged app from stalling a keystroke inside a mode ([#1251](https://github.com/y3owk1n/neru/issues/1251)) ([e70dc86](https://github.com/y3owk1n/neru/commit/e70dc86c3d4147078a3e5a06d48219fafeba1ead))
* **modes:** keep the keyboard captured across a mode-to-mode switch ([#1519](https://github.com/y3owk1n/neru/issues/1519)) ([d07174f](https://github.com/y3owk1n/neru/commit/d07174fea79617718e53aaf249f0192098def71e))
* **modes:** stop the monitor-move lock test failing on a busy machine ([#1247](https://github.com/y3owk1n/neru/issues/1247)) ([b11d008](https://github.com/y3owk1n/neru/commit/b11d00868abd731ccfeea723a13c624bc3f61e67))
* **nix:** stop the Linux source build failing on a rejected pipewire cflag ([#1517](https://github.com/y3owk1n/neru/issues/1517)) ([0b67937](https://github.com/y3owk1n/neru/commit/0b67937c12d79d1a84095750a0465f38d2d49475))
* **overlay:** honour generic font aliases in the monitor picker and virtual pointer ([#1336](https://github.com/y3owk1n/neru/issues/1336)) ([4f7d684](https://github.com/y3owk1n/neru/commit/4f7d684949d08a491e84ef39e94da186c19877d2))
* **overlay:** honour the virtual pointer's char and font size defaults on macOS ([#1358](https://github.com/y3owk1n/neru/issues/1358)) ([297f4e4](https://github.com/y3owk1n/neru/commit/297f4e449f7370ecdb1f805eb41ec72f4584c69a))
* **overlay:** keep odd-sized badges at their full size ([#1330](https://github.com/y3owk1n/neru/issues/1330)) ([bcc63f7](https://github.com/y3owk1n/neru/commit/bcc63f7df1805596786eebe7b938ae54150809ec))
* **overlay:** report a hint label placement the macOS overlay cannot draw ([#1360](https://github.com/y3owk1n/neru/issues/1360)) ([d7b5844](https://github.com/y3owk1n/neru/commit/d7b5844b435f810269f9bcbf933a8aa7f01910e6))
* **overlay:** report a hint search input anchor the overlay cannot place ([#1356](https://github.com/y3owk1n/neru/issues/1356)) ([e1d5558](https://github.com/y3owk1n/neru/commit/e1d55587c1762aeff75eab0217c5866fa66a4b62))
* **overlay:** resolve each font family name from its own spelling ([#1308](https://github.com/y3owk1n/neru/issues/1308)) ([c053f52](https://github.com/y3owk1n/neru/commit/c053f529cb53b84a3452021440183b1f2d46f971))
* **overlay:** resolve generic font names the same way on every platform ([#1290](https://github.com/y3owk1n/neru/issues/1290)) ([8accea2](https://github.com/y3owk1n/neru/commit/8accea26ac1e32f559a6c892ac66fecaed4a7804))
* **overlay:** stop Linux crashing when the overlay is torn down mid-animation ([#1419](https://github.com/y3owk1n/neru/issues/1419)) ([d639a2b](https://github.com/y3owk1n/neru/commit/d639a2b6a7b52b66cc8bcae1065ba9a14e71eaa1))
* **scroll:** anchor scrolls where the cursor is headed during animated moves ([#1182](https://github.com/y3owk1n/neru/issues/1182)) ([c56be6b](https://github.com/y3owk1n/neru/commit/c56be6bd2414b242231a7774622af3ec32d4f8d9))
* stop warning about a logger flush that never could succeed ([#1388](https://github.com/y3owk1n/neru/issues/1388)) ([303a2e8](https://github.com/y3owk1n/neru/commit/303a2e88acda423b3e6e7a83e54c549dda8759ba))
* **windows:** honour hints.ui.placement instead of pinning every label to the element corner ([#1367](https://github.com/y3owk1n/neru/issues/1367)) ([4fd6d76](https://github.com/y3owk1n/neru/commit/4fd6d76e881794e29c00d13848e1c631207c90e5))
* **windows:** keep the daemon alive across thousands of mode activations ([#1526](https://github.com/y3owk1n/neru/issues/1526)) ([9733a3e](https://github.com/y3owk1n/neru/commit/9733a3e7368df9504c86a7c850738e26bd8f0bbb))


### Performance Improvements

* **linux:** paint the grid subgrid and its pointer in one repaint ([#1510](https://github.com/y3owk1n/neru/issues/1510)) ([7696232](https://github.com/y3owk1n/neru/commit/769623212903694d300db85bbf02abfb5882afe7))
* **windows:** stop re-resolving the font family on every drawn overlay label ([#1361](https://github.com/y3owk1n/neru/issues/1361)) ([c68f80b](https://github.com/y3owk1n/neru/commit/c68f80b85fec1048cf1469eb6d178467782fa761))

## [1.50.0](https://github.com/y3owk1n/neru/compare/v1.49.0...v1.50.0) (2026-08-04)


### Features

* **action:** add `--bail-on-error` to stop a sequence at a failure ([#1140](https://github.com/y3owk1n/neru/issues/1140)) ([02c01da](https://github.com/y3owk1n/neru/commit/02c01dae5fe2eddd4da702f6d8df105092555b38))
* **action:** add `--slot` for named cursor marks ([#1145](https://github.com/y3owk1n/neru/issues/1145)) ([ce5d664](https://github.com/y3owk1n/neru/commit/ce5d664cd92766b04a4555b3ecbea2046f475f7d))
* **action:** add `move_cell` for same-layer grid navigation ([#1138](https://github.com/y3owk1n/neru/issues/1138)) ([5abc492](https://github.com/y3owk1n/neru/commit/5abc4920fa96a8fcd153bc796040f1f5080c6596))
* **action:** add `run` for ordered action sequences ([#1139](https://github.com/y3owk1n/neru/issues/1139)) ([224b1ed](https://github.com/y3owk1n/neru/commit/224b1edc0e17c44e596c310e62e532f6e8ec2876))
* **action:** hold, release, and toggle any mouse button ([#1119](https://github.com/y3owk1n/neru/issues/1119)) ([f92b475](https://github.com/y3owk1n/neru/commit/f92b475b8c2f804e819a970b8dcd2859f0c6ee67))
* **cli:** add `--json` output to `neru status` ([#1143](https://github.com/y3owk1n/neru/issues/1143)) ([887101b](https://github.com/y3owk1n/neru/commit/887101b5bb3af361e9c5b21260d6ff3b008f4597))
* **cli:** add `--state` to the toggles and a `macro` command ([#1144](https://github.com/y3owk1n/neru/issues/1144)) ([3931d0f](https://github.com/y3owk1n/neru/commit/3931d0f5e1a8d7c10ac1ae84151d3c7c7fe9c8ca))
* **config:** add `[macros]` for named, reusable action sequences ([#1141](https://github.com/y3owk1n/neru/issues/1141)) ([97597b4](https://github.com/y3owk1n/neru/commit/97597b466ca325cd9ceb01b38373fca170c1c7ee))
* **config:** cross-platform role vocabulary for clickable_roles ([#1124](https://github.com/y3owk1n/neru/issues/1124)) ([204cacc](https://github.com/y3owk1n/neru/commit/204cacc9343f5b894e1a55d3b8eeb1605e4945de))
* **held_repeat:** accelerate step distance while a key is held ([#1120](https://github.com/y3owk1n/neru/issues/1120)) ([ef9e12c](https://github.com/y3owk1n/neru/commit/ef9e12ca46f2a750e6ded380215abee0b367d2d0))
* **linux,wayland:** resolve focused application ([#1105](https://github.com/y3owk1n/neru/issues/1105)) ([ff0c6fe](https://github.com/y3owk1n/neru/commit/ff0c6fef0aebe38a5fc68cafd72bb9ec36c217f4))
* **linux,windows:** support function keys F13 through F24 ([#1118](https://github.com/y3owk1n/neru/issues/1118)) ([7303270](https://github.com/y3owk1n/neru/commit/73032709151d814197858041779940ad8bcb5dca))
* **linux:** event-driven focused-app changes for per-app config ([#1115](https://github.com/y3owk1n/neru/issues/1115)) ([8c9500c](https://github.com/y3owk1n/neru/commit/8c9500c3dc4f39f9166649b5bedbdef50c1ca402))
* **linux:** feed keys through uinput when /dev/uinput is writable ([#1130](https://github.com/y3owk1n/neru/issues/1130)) ([04c885b](https://github.com/y3owk1n/neru/commit/04c885b1bab37c549884ab60b1d1bc944f018b19))
* **linux:** hint arrows for top/bottom placement ([#1111](https://github.com/y3owk1n/neru/issues/1111)) ([6a4112b](https://github.com/y3owk1n/neru/commit/6a4112bc06a2ba69413989364b292869e5818b79))
* **linux:** modifier passthrough on Wayland evdev ([#1109](https://github.com/y3owk1n/neru/issues/1109)) ([31c84f8](https://github.com/y3owk1n/neru/commit/31c84f8f78cf022af6d801e6651dfd1af2eec322))
* **linux:** mouse action indicator on X11 and Wayland ([#1110](https://github.com/y3owk1n/neru/issues/1110)) ([c907c7a](https://github.com/y3owk1n/neru/commit/c907c7ae1c401bdb930ed5b79003eac9bf9d27b3))
* **linux:** multi-monitor parity for X11 and wlroots/KWin ([#1125](https://github.com/y3owk1n/neru/issues/1125)) ([a066493](https://github.com/y3owk1n/neru/commit/a06649336963a790e7173ff98586d2f5ce076f44))
* **linux:** smooth cursor animation for X11 and Wayland ([#1108](https://github.com/y3owk1n/neru/issues/1108)) ([13dc1ba](https://github.com/y3owk1n/neru/commit/13dc1ba1394c5d99d3138fb4b1e64635d186679c))
* **linux:** Wayland hints support, app watcher, and overlay fixes ([#1107](https://github.com/y3owk1n/neru/issues/1107)) ([2988aa4](https://github.com/y3owk1n/neru/commit/2988aa4f3ee700a6e8edc786134b7b565e1b2e77))
* **modes:** add `--on-exit` flag to modes ([#1131](https://github.com/y3owk1n/neru/issues/1131)) ([f8ba0cf](https://github.com/y3owk1n/neru/commit/f8ba0cf5bd19e7566c47874635ba8721f2d9e910))


### Bug Fixes

* **action:** make `feed --mode` a discrete press-and-release ([#1128](https://github.com/y3owk1n/neru/issues/1128)) ([421be62](https://github.com/y3owk1n/neru/commit/421be628960203bd64a0dc9ac34510050487e65b))
* **config:** accept comma-separated action chains in hotkey bindings ([#1132](https://github.com/y3owk1n/neru/issues/1132)) ([593543b](https://github.com/y3owk1n/neru/commit/593543b5d63b0b2b75f5c4ef08d32f0d7f8bd0e3))
* **config:** report an invalid reload instead of blocking on the alert ([#1142](https://github.com/y3owk1n/neru/issues/1142)) ([77282a5](https://github.com/y3owk1n/neru/commit/77282a5d804d9549865a5c21592172c96dc2e0d5))
* **darwin:** enable clang-tidy analysis and fix the findings ([#1155](https://github.com/y3owk1n/neru/issues/1155)) ([e18057f](https://github.com/y3owk1n/neru/commit/e18057f307c7bc601199b4ce4594c2582d5069e7))
* **darwin:** invalidate CGEventTap Mach port before releasing it ([#1150](https://github.com/y3owk1n/neru/issues/1150)) ([867e717](https://github.com/y3owk1n/neru/commit/867e717ab9cfcbb6c20b60924a3b12553770bb98))
* **darwin:** keep cursor accurate and visible under Accessibility Zoom ([#1117](https://github.com/y3owk1n/neru/issues/1117)) ([b5e5a8b](https://github.com/y3owk1n/neru/commit/b5e5a8b19dbadfbed547975fab70fabaef3c230d))
* **darwin:** release AX elements leaked during accessibility priming ([#1152](https://github.com/y3owk1n/neru/issues/1152)) ([e1b9e9b](https://github.com/y3owk1n/neru/commit/e1b9e9b4a85e624106011e63cc044015769a690c))
* **darwin:** skip WindowServer work for healthy overlays on Space changes ([#1151](https://github.com/y3owk1n/neru/issues/1151)) ([da0373d](https://github.com/y3owk1n/neru/commit/da0373dc37733a5720bec5e1857c10cb53dfb983))
* **linux:** bound AT-SPI calls and surface real hints failures ([#1121](https://github.com/y3owk1n/neru/issues/1121)) ([09680e8](https://github.com/y3owk1n/neru/commit/09680e8c78d0a234bdc1f0e07efe1936da3b8aeb))
* **linux:** honor XDG base directory environment variables ([#1171](https://github.com/y3owk1n/neru/issues/1171)) ([d22e474](https://github.com/y3owk1n/neru/commit/d22e47449f5875b3332732e236db850e0d46d4a9))
* **linux:** render overlays properly on the selected monitor ([#1129](https://github.com/y3owk1n/neru/issues/1129)) ([fd2def9](https://github.com/y3owk1n/neru/commit/fd2def9979fb73a085bb3071841bfc4ffb593ad4))
* **linux:** stop hints clearing on Wayland refresh ([#1113](https://github.com/y3owk1n/neru/issues/1113)) ([83970f0](https://github.com/y3owk1n/neru/commit/83970f0d4ea55dd5bb6c4332f6ed7e4758da2bae))
* report Linux capabilities from live probes and cover the whole grid ([#1136](https://github.com/y3owk1n/neru/issues/1136)) ([fc178e0](https://github.com/y3owk1n/neru/commit/fc178e0c7cf9745375dd2193e7afdc264e82c34b))
* **systray:** unify tray icon assets and honor SetIcon everywhere ([#1172](https://github.com/y3owk1n/neru/issues/1172)) ([2e63f1e](https://github.com/y3owk1n/neru/commit/2e63f1eaff5ab3a02f9c048c4f44ff059bf96f73))


### Performance Improvements

* **linux:** resolve focused frame without scanning the whole a11y bus ([#1122](https://github.com/y3owk1n/neru/issues/1122)) ([d2934f1](https://github.com/y3owk1n/neru/commit/d2934f1ae92175c690fe24ffb3f0fbca2d9676fd))
* **linux:** use AT-SPI Collection.GetMatches for hint element collection ([#1114](https://github.com/y3owk1n/neru/issues/1114)) ([b812044](https://github.com/y3owk1n/neru/commit/b812044ca430ba2a3c9a83ba62fd27eb6a1c1627))

## [1.49.0](https://github.com/y3owk1n/neru/compare/v1.48.0...v1.49.0) (2026-07-27)


### Features

* **config:** add `--no-reload` for `set` and add `reset` ([#1083](https://github.com/y3owk1n/neru/issues/1083)) ([2920864](https://github.com/y3owk1n/neru/commit/292086496bcaacea9edcc290eb11a13168f6ce71))
* **config:** persistent `config set` via `override` files ([#1082](https://github.com/y3owk1n/neru/issues/1082)) ([6398fa5](https://github.com/y3owk1n/neru/commit/6398fa5c96df784bd102e37b5bda8bdb9192287b))
* **install:** unify the Windows binary, add cross-platform uninstall ([#1103](https://github.com/y3owk1n/neru/issues/1103)) ([fc8e1f0](https://github.com/y3owk1n/neru/commit/fc8e1f09ad4947b10742cd1024238f792a859fdb))
* **linux:** support animation for recursive grid ([#1089](https://github.com/y3owk1n/neru/issues/1089)) ([b800247](https://github.com/y3owk1n/neru/commit/b8002472206c1f13b11eed9c39f846ba26217fcf))
* **recursive_grid:** add `--zoom-to-depth` flag ([#1077](https://github.com/y3owk1n/neru/issues/1077)) ([3dfe895](https://github.com/y3owk1n/neru/commit/3dfe895c3c69b5cf573e1075019c58e51d0b9cb0))


### Bug Fixes

* **linux,wayland:** make evdev capture persistent with kb hotplug support ([#1086](https://github.com/y3owk1n/neru/issues/1086)) ([e345661](https://github.com/y3owk1n/neru/commit/e34566154ca4d39c2820ef8e82130e292281ae2a))
* **linux,wayland:** prevent hotpulgLoop busy wait ([#1088](https://github.com/y3owk1n/neru/issues/1088)) ([c519875](https://github.com/y3owk1n/neru/commit/c5198756531e0fdaafa83cfa5391dc6db3cd42ec))
* **linux,wayland:** prevent stale evdev state from causing stuck keys after grab ([#1087](https://github.com/y3owk1n/neru/issues/1087)) ([cdd466a](https://github.com/y3owk1n/neru/commit/cdd466a547f72923210687dbb4b3848bbcfac7f0))
* **linux,wayland:** sync cursor before mode activation ([#1091](https://github.com/y3owk1n/neru/issues/1091)) ([f94f72a](https://github.com/y3owk1n/neru/commit/f94f72a3095c2bad6f7754bf0c2409bf3c984f86))
* **linux,wayland:** use compositor keymap to respect XKB options ([#1097](https://github.com/y3owk1n/neru/issues/1097)) ([fb4fe8e](https://github.com/y3owk1n/neru/commit/fb4fe8e08c5f10c6cfe210adc2ac2b3b32abaaca))
* **linux:** disable default global hotkeys to avoid collisions ([#1081](https://github.com/y3owk1n/neru/issues/1081)) ([3625f39](https://github.com/y3owk1n/neru/commit/3625f3957969025bae9913d5c8e71bea0e77ad80))
* **linux:** gate AT-SPI accessibility init and ensure reset on quit ([#1085](https://github.com/y3owk1n/neru/issues/1085)) ([986f064](https://github.com/y3owk1n/neru/commit/986f064526d0884ec52dae437f6c1e66b3ea1427))
* **linux:** recover evdev global hotkeys post-sleep and fix health check ([#1092](https://github.com/y3owk1n/neru/issues/1092)) ([154ae6c](https://github.com/y3owk1n/neru/commit/154ae6cd60c8cb1a0cab52b14de075502c9e4f43))
* **linux:** resolve evdev hotkey deadlock post-suspend and preserve RemoteDesktop session ([#1094](https://github.com/y3owk1n/neru/issues/1094)) ([16be957](https://github.com/y3owk1n/neru/commit/16be957ca40db63d278fd766d5e82ecca1095d82))
* replace startup warning on launch with dynamic capability notice ([#1084](https://github.com/y3owk1n/neru/issues/1084)) ([03b2d5c](https://github.com/y3owk1n/neru/commit/03b2d5cb096e9d5ca818a855da8fe701c4a55007))


### Documentation

* update cross platform feature parity with details ([#1095](https://github.com/y3owk1n/neru/issues/1095)) ([6a9842b](https://github.com/y3owk1n/neru/commit/6a9842b5eb4773bc122bf21cff4a1f225b5b2175))

## [1.48.0](https://github.com/y3owk1n/neru/compare/v1.47.0...v1.48.0) (2026-07-20)


### Features

* allow `--modifier` in mode `--action` ([#1040](https://github.com/y3owk1n/neru/issues/1040)) ([ba7cb19](https://github.com/y3owk1n/neru/commit/ba7cb198721734b48a49bcda97f555830e02a12c))
* allow multiple clicks for `--action` and `action` ([#1039](https://github.com/y3owk1n/neru/issues/1039)) ([afea90a](https://github.com/y3owk1n/neru/commit/afea90a6bcbf6a68597055b47f34e49c021bc227))
* **cli:** add `neru config set` for runtime config changes ([#1071](https://github.com/y3owk1n/neru/issues/1071)) ([a130074](https://github.com/y3owk1n/neru/commit/a130074758f1a1fb42e2c1a76e21772189dd1d94))
* **darwin,action:** add hide and show system cursor action with virtual pointer ([#1059](https://github.com/y3owk1n/neru/issues/1059)) ([b3d6feb](https://github.com/y3owk1n/neru/commit/b3d6feb6c66e560e1309f5e494d3eb4de72295d2))
* **darwin,hints:** auto-detect bundle types ([#1035](https://github.com/y3owk1n/neru/issues/1035)) ([db5682f](https://github.com/y3owk1n/neru/commit/db5682f5c6cf1609b227ea94c0ef59d2f0cb2551))
* **hints,cli:** add `--hide-on-empty-search` flag when search is empty ([#1044](https://github.com/y3owk1n/neru/issues/1044)) ([a850c32](https://github.com/y3owk1n/neru/commit/a850c32419b0a70b5cdd1b6a34fabc0044f5b650))
* **hints,vision,darwin:** add `--split-word` flag for vision only ([#1041](https://github.com/y3owk1n/neru/issues/1041)) ([dfc76db](https://github.com/y3owk1n/neru/commit/dfc76db0b2be5e2978cf247b953843b8091589b8))
* make virtual pointer fully customisable ([#1061](https://github.com/y3owk1n/neru/issues/1061)) ([7c18422](https://github.com/y3owk1n/neru/commit/7c18422d150f7c942da8ec3e25932b3a861dff71))
* **recursive_grid,config:** add `label_autohide_multiplier` to hide cramped labels ([#1054](https://github.com/y3owk1n/neru/issues/1054)) ([d8c4eb3](https://github.com/y3owk1n/neru/commit/d8c4eb3052253cff14bde400b048aab84cd3d68b))
* **recursive_grid:** add `label_char` and `sub_key_preview_label_char` config options ([#1045](https://github.com/y3owk1n/neru/issues/1045)) ([d95bb36](https://github.com/y3owk1n/neru/commit/d95bb36bc92870f76b4ccfa59bd0e276f6eac6cb))


### Bug Fixes

* **cli:** write output to stdout so that they are pipeable ([#1047](https://github.com/y3owk1n/neru/issues/1047)) ([bcddd01](https://github.com/y3owk1n/neru/commit/bcddd01df2816e6ae72b641c1cca904f7f7a5f5d))
* **config:** ensure `app_configs` merges properly without defaults ([#1042](https://github.com/y3owk1n/neru/issues/1042)) ([204c0fd](https://github.com/y3owk1n/neru/commit/204c0fde54faef63ce3179de17e1ebbbf8a1aa41))
* **darwin:** auto-rehide cursor when macOS reveal it ([#1065](https://github.com/y3owk1n/neru/issues/1065)) ([a2f6184](https://github.com/y3owk1n/neru/commit/a2f61841914af0a806e26b2bbd3ff75c43957e08))
* **darwin:** use a lightweight handler for space changes ([#1032](https://github.com/y3owk1n/neru/issues/1032)) ([83351be](https://github.com/y3owk1n/neru/commit/83351be839de0f5955ce48dbf4767a56d64ca8a4))
* guard against integer overflow in allocation size computations ([#1074](https://github.com/y3owk1n/neru/issues/1074)) ([f7136b9](https://github.com/y3owk1n/neru/commit/f7136b91a834fc4d53c6b1faa3bc7d49e8805f8b))
* **hints:** separate `cycle_hint` from action execution ([#1043](https://github.com/y3owk1n/neru/issues/1043)) ([b65861f](https://github.com/y3owk1n/neru/commit/b65861f7cec9302674a8496737ec0bbee3b6ef02))
* **linux,wayland:** sync cursor cache after move relative ([#1056](https://github.com/y3owk1n/neru/issues/1056)) ([b0f6a97](https://github.com/y3owk1n/neru/commit/b0f6a97bb08d22986aaec6eee5e87faba53cc784))
* **linux,windows:** ensure proper render for configured virtual pointer ([#1063](https://github.com/y3owk1n/neru/issues/1063)) ([2f859e1](https://github.com/y3owk1n/neru/commit/2f859e16726c7b214871f9ddf9883f9a5b7f3a39))
* **linux:** add nocgo stubs for consistency ([#1037](https://github.com/y3owk1n/neru/issues/1037)) ([2c27777](https://github.com/y3owk1n/neru/commit/2c277774d9a50a3c5abf2ebd5355732a7724ca45))
* **linux:** ensure subkey preview autohide checks the subcell dimensions ([#1066](https://github.com/y3owk1n/neru/issues/1066)) ([c1a436d](https://github.com/y3owk1n/neru/commit/c1a436d1ed1f610bdc363de36e90228ae8ac0cd1))
* **linux:** use native relative pointer motion ([#1055](https://github.com/y3owk1n/neru/issues/1055)) ([542866f](https://github.com/y3owk1n/neru/commit/542866f1fb822b02b5655e511cfc9628bfb2b4aa))
* **recursive_grid,darwin:** pass font family to sub-key preview renderer ([#1048](https://github.com/y3owk1n/neru/issues/1048)) ([75ac644](https://github.com/y3owk1n/neru/commit/75ac6446df9b715dfb1671d9b60d241146f0c020))
* **recursive_grid,overlay:** evenly distribute cells and round centers to nearest pixel ([#1046](https://github.com/y3owk1n/neru/issues/1046)) ([e0fee73](https://github.com/y3owk1n/neru/commit/e0fee73364a0f8c8a2e88bfce880c22f5eb3155f))
* **recursive_grid:** distribute remainder pixels contiguiously ([#1062](https://github.com/y3owk1n/neru/issues/1062)) ([b9d2367](https://github.com/y3owk1n/neru/commit/b9d23673dd0784f09a084e88c3852f27e6e3d3da))


### Documentation

* **cli:** rewrite with proper grouping ([#1068](https://github.com/y3owk1n/neru/issues/1068)) ([860db8b](https://github.com/y3owk1n/neru/commit/860db8b0960736ca9e88640f243061fce43a5cad))
* **troubleshooting:** Add notes about element size and element type, clean up Electron/Browser troubleshooting ([#1029](https://github.com/y3owk1n/neru/issues/1029)) ([e6d0211](https://github.com/y3owk1n/neru/commit/e6d0211d96b0b994c7f5e64ecf148e42160caa7b))
* **troubleshooting:** explain missing hints on multi-monitor setups ([#1031](https://github.com/y3owk1n/neru/issues/1031)) ([14ec9ed](https://github.com/y3owk1n/neru/commit/14ec9ed68bd792ca2d3cf62a78f8a55d5f979ba4))

## [1.47.0](https://github.com/y3owk1n/neru/compare/v1.46.1...v1.47.0) (2026-07-13)


### Features

* add `app_configs` for global hotkey overrides ([#1008](https://github.com/y3owk1n/neru/issues/1008)) ([b1a4c67](https://github.com/y3owk1n/neru/commit/b1a4c67ac18164ba2ae3ac0978d3bc21f8802108))
* **cli,action:** add `--mode` flag to `action feed` to feed keys into neru ([#999](https://github.com/y3owk1n/neru/issues/999)) ([fe23531](https://github.com/y3owk1n/neru/commit/fe235314b7ce4d65fb398a1f74d111f3a3a26853))
* **hotkeys:** let per-mode hotkeys override a global hotkey on the same key ([#993](https://github.com/y3owk1n/neru/issues/993)) ([c95ccf5](https://github.com/y3owk1n/neru/commit/c95ccf5225a32551eb7ec6f8667f439a6524e447))
* **linux,wayland,kde:** add `action feed` support ([#1013](https://github.com/y3owk1n/neru/issues/1013)) ([c28300b](https://github.com/y3owk1n/neru/commit/c28300bc24773815f1c37d22ee4d70023247650e))


### Bug Fixes

* **darwin,stick_modifier:** prevent random sticky modifier toggles ([#1011](https://github.com/y3owk1n/neru/issues/1011)) ([22bc23c](https://github.com/y3owk1n/neru/commit/22bc23c3439c1dd8e8a5e756381c8d5e87ac0a7d))
* **hints:** keep labels on screen during refresh instead of blanking ([#1012](https://github.com/y3owk1n/neru/issues/1012)) ([4638626](https://github.com/y3owk1n/neru/commit/4638626da0e63a7938e7eaa921b65728c5acbaa5))
* **hints:** lower down `minElementSize` to 10 for smaller sized hints ([#1020](https://github.com/y3owk1n/neru/issues/1020)) ([eefb876](https://github.com/y3owk1n/neru/commit/eefb8762949158d74c5ac01f3a3c48af00ecbbe4))
* **linux,kde:** work around KDE EIS keyboard drop bug ([#1021](https://github.com/y3owk1n/neru/issues/1021)) ([8ff4a32](https://github.com/y3owk1n/neru/commit/8ff4a322d767b346d0b7217799f405179ea066ef))
* **linux,recursive_grid:** render subkey preview properly when enabled ([#995](https://github.com/y3owk1n/neru/issues/995)) ([1da2cd2](https://github.com/y3owk1n/neru/commit/1da2cd2db59d92db9c022d8d10a71ede209b94b7))
* **linux:** recover from stale evdev/libei connections after sleep and config reload ([#1023](https://github.com/y3owk1n/neru/issues/1023)) ([a43eb4e](https://github.com/y3owk1n/neru/commit/a43eb4e14b4a519a37295eea9c42d04736fabdee))
* lower down minimum font size to `1` and add missing validations ([#1024](https://github.com/y3owk1n/neru/issues/1024)) ([c196b93](https://github.com/y3owk1n/neru/commit/c196b93026dd763e6f519c45a39784a0360e9165))


### Documentation

* add bernatGene config showcase ([#1010](https://github.com/y3owk1n/neru/issues/1010)) ([32958a6](https://github.com/y3owk1n/neru/commit/32958a6b2e0582d651a7d0d73ef6dcb52f4680f8))
* **tips:** add commands to open a new window and edit config tips ([#997](https://github.com/y3owk1n/neru/issues/997)) ([d2816d3](https://github.com/y3owk1n/neru/commit/d2816d3b933410026fa9c599b642c6da88510888))
* **tips:** add mode-cycling and element-targeted shortcut recipes ([#1004](https://github.com/y3owk1n/neru/issues/1004)) ([fcbcd5b](https://github.com/y3owk1n/neru/commit/fcbcd5b33969c9801f0542f74af29359972b99cc))

## [1.46.1](https://github.com/y3owk1n/neru/compare/v1.46.0...v1.46.1) (2026-07-07)


### Bug Fixes

* **darwin,ci:** pin arm64 CI runner & enforfe macos 14 minimum ([#990](https://github.com/y3owk1n/neru/issues/990)) ([e80285b](https://github.com/y3owk1n/neru/commit/e80285b93a44bc863035f04b6c653a8a46278a0b))

## [1.46.0](https://github.com/y3owk1n/neru/compare/v1.45.0...v1.46.0) (2026-07-06)


### Features

* **cli:** add `--bail` flag to `wait_for_mode_exit` for chain abort-on-cancel ([#970](https://github.com/y3owk1n/neru/issues/970)) ([92289a2](https://github.com/y3owk1n/neru/commit/92289a225008f84b47a7803317d1ef7f25b34f27))
* **darwin:** new `monitor_select` mode with overlay ([#963](https://github.com/y3owk1n/neru/issues/963)) ([6ba2aab](https://github.com/y3owk1n/neru/commit/6ba2aabc82f7712ec4d9b2f8ef78aa473c82588b))
* **darwin:** replace Carbon hotkeys with per-hotkey CGEventTaps ([#967](https://github.com/y3owk1n/neru/issues/967)) ([fd77dd5](https://github.com/y3owk1n/neru/commit/fd77dd5e5299fb0a76ca2fcf761ed6579798b165))
* **linux,kde:** add support for KDE linux ([#931](https://github.com/y3owk1n/neru/issues/931)) ([b7563a4](https://github.com/y3owk1n/neru/commit/b7563a4f9d2000e343e54fae8f6ff72e3a8da474))


### Bug Fixes

* **darwin,monitor_select:** allow current monitor to be selectable ([#964](https://github.com/y3owk1n/neru/issues/964)) ([ad2dcb5](https://github.com/y3owk1n/neru/commit/ad2dcb5c4c69c8b2e86634f9944c0e5d2d0877d7))
* **darwin,monitor_select:** remove unneeded `isCurrent` theming ([#965](https://github.com/y3owk1n/neru/issues/965)) ([242e37b](https://github.com/y3owk1n/neru/commit/242e37b539c6e6050530bb100c3a27126e35e979))
* **darwin:** keep indicators visible after wake changes ([#962](https://github.com/y3owk1n/neru/issues/962)) ([444ccf9](https://github.com/y3owk1n/neru/commit/444ccf907de4c8fb9193bec871fed864e2063216))
* **darwin:** keep mode indicator visible across Spaces ([#956](https://github.com/y3owk1n/neru/issues/956)) ([34b9499](https://github.com/y3owk1n/neru/commit/34b94998015cb42a9edf48a22bf90a135c799495))
* **windows:** correct active monitor detection ([#966](https://github.com/y3owk1n/neru/issues/966)) ([b7b03e1](https://github.com/y3owk1n/neru/commit/b7b03e1405158841ab38ce1b0017c8b2c7f785bf))

## [1.45.0](https://github.com/y3owk1n/neru/compare/v1.44.1...v1.45.0) (2026-06-29)


### Features

* **hints:** add `label_direction` with different algo ([#934](https://github.com/y3owk1n/neru/issues/934)) ([9cf45b7](https://github.com/y3owk1n/neru/commit/9cf45b76cda3c6da801271dd470f224b5ed0851a))
* **linux,wayland:** render overlay at output buffer scale ([#955](https://github.com/y3owk1n/neru/issues/955)) ([8c8482a](https://github.com/y3owk1n/neru/commit/8c8482a6a67c1462a9ab8b12fb692e0a4260db9a))
* **windows,overlay:** rewrite overlay renderenig with real per-pixel alpha and full theme support ([#950](https://github.com/y3owk1n/neru/issues/950)) ([8b1fa57](https://github.com/y3owk1n/neru/commit/8b1fa57d46bc067254174906f36511b78d6f3e4a))
* **windows:** add native alert dialogs for validation and startup ([#948](https://github.com/y3owk1n/neru/issues/948)) ([1b52c02](https://github.com/y3owk1n/neru/commit/1b52c02cc0274a3c02698ab925107c20fc35febd))
* **windows:** embed app icon in .exe ([#949](https://github.com/y3owk1n/neru/issues/949)) ([90850f0](https://github.com/y3owk1n/neru/commit/90850f00608a9dccd21f9436d54772d809269262))
* **windows:** initial basic support implementation ([2b637ba](https://github.com/y3owk1n/neru/commit/2b637ba07bc43e91827ace74f4e4f6608bb8c9d1))


### Bug Fixes

* **darwin,overlay:** keep mode indicator visible after reactivation ([#936](https://github.com/y3owk1n/neru/issues/936)) ([c41f96f](https://github.com/y3owk1n/neru/commit/c41f96f083de0badf7df74b880e1e6583043c9b0))
* **grid:** avoid overlay redraw flash on mode exit ([#954](https://github.com/y3owk1n/neru/issues/954)) ([5f07607](https://github.com/y3owk1n/neru/commit/5f076074485a8a26c523bb92861bcd5578c333e6))
* **linux,wayland:** prevent keyboard grab leak from evdev EINTR and blocked poll ([#953](https://github.com/y3owk1n/neru/issues/953)) ([d1bea3d](https://github.com/y3owk1n/neru/commit/d1bea3d7ac6978b0f22d1b00abeefeff8331a423))
* **windows,config:** use proper windows path for config, shell and path validation ([#943](https://github.com/y3owk1n/neru/issues/943)) ([c679e6f](https://github.com/y3owk1n/neru/commit/c679e6fd0708384907b49632d7e17d09707fb860))
* **windows,hints:** render badges atomically for correct z index ([#952](https://github.com/y3owk1n/neru/issues/952)) ([208db03](https://github.com/y3owk1n/neru/commit/208db036f2eddb1999cf56263247be1a3d477b76))
* **windows:** align roles for hints and fix styling ([#951](https://github.com/y3owk1n/neru/issues/951)) ([7677bb4](https://github.com/y3owk1n/neru/commit/7677bb4bca27d5ea73a41af2c9f9f75bc4e29529))
* **windows:** auto launch daemon when running .exe ([#944](https://github.com/y3owk1n/neru/issues/944)) ([6d504ef](https://github.com/y3owk1n/neru/commit/6d504ef8b3bd922a7eed2dfda19855ab61224fef))
* **windows:** consume non-modifier key-down events to prevent passthrough to apps ([#947](https://github.com/y3owk1n/neru/issues/947)) ([a10a27a](https://github.com/y3owk1n/neru/commit/a10a27a6bcf842ce6224f2b0066cef3a99e28b71))
* **windows:** ensure exe launches and quit properly ([#946](https://github.com/y3owk1n/neru/issues/946)) ([f12d0cd](https://github.com/y3owk1n/neru/commit/f12d0cd3e1876eeff2d50696abac6ec49591602c))

## [1.44.1](https://github.com/y3owk1n/neru/compare/v1.44.0...v1.44.1) (2026-06-13)


### Bug Fixes

* **linux,wayland:** send 1-notch scroll events to prevent clipping ([#927](https://github.com/y3owk1n/neru/issues/927)) ([0a12df9](https://github.com/y3owk1n/neru/commit/0a12df94358f2f3f16d9c08dfc9309e581bff154))
* **linux:** badge overlay to follow cursor pointer ([#920](https://github.com/y3owk1n/neru/issues/920)) ([5288eee](https://github.com/y3owk1n/neru/commit/5288eee91023b45ca5c0399e618b38adde2dbf02))
* **linux:** improve sticky modifier detection ([#926](https://github.com/y3owk1n/neru/issues/926)) ([8c685dd](https://github.com/y3owk1n/neru/commit/8c685ddfdfdaec3af7d6b2f6d08bf012fd7c5ce8))
* resolve fonts via ports on all platforms ([#928](https://github.com/y3owk1n/neru/issues/928)) ([e807897](https://github.com/y3owk1n/neru/commit/e807897417b51db1b5ce14789a8a0ed98a43a3a8))

## [1.44.0](https://github.com/y3owk1n/neru/compare/v1.43.0...v1.44.0) (2026-06-11)


### Features

* add `--toggle` flag for all modes ([#910](https://github.com/y3owk1n/neru/issues/910)) ([80725a4](https://github.com/y3owk1n/neru/commit/80725a435fbcc82e648e1fa7ed66b5337f0e8bbd))
* **cli:** remove actions `space`, `move_window_to_space` and `focus_window` ([#902](https://github.com/y3owk1n/neru/issues/902)) ([088f535](https://github.com/y3owk1n/neru/commit/088f535c208897edde57c67aee03782395effa5c))
* **config:** make held-key repeat configurable ([#914](https://github.com/y3owk1n/neru/issues/914)) ([0230a63](https://github.com/y3owk1n/neru/commit/0230a63f8f10412ee4388d4bb4b69655a9409095))
* **default-config:** tweak `recursive_grid.min_size_*` to 1px ([#913](https://github.com/y3owk1n/neru/issues/913)) ([219015c](https://github.com/y3owk1n/neru/commit/219015c3b2f9bb16d38a118c092d614a60b6b392))
* **linux,overlay:** hook grid colors into theme ([8b5df46](https://github.com/y3owk1n/neru/commit/8b5df462410bdfc53da435ed780814a7a895fe04))
* **linux:** detect dark mode via xdg portal + kdeglobals ([#892](https://github.com/y3owk1n/neru/issues/892)) ([34d9db4](https://github.com/y3owk1n/neru/commit/34d9db4230b0206a9dd85409dfdbfc547addecd8))
* **linux:** proper theme observer for mode changes ([#918](https://github.com/y3owk1n/neru/issues/918)) ([8b5df46](https://github.com/y3owk1n/neru/commit/8b5df462410bdfc53da435ed780814a7a895fe04))
* **systray:** add `Open in Editor` for config ([#911](https://github.com/y3owk1n/neru/issues/911)) ([c8e12f7](https://github.com/y3owk1n/neru/commit/c8e12f7a4634989e23ace891c0ed80354ecd5981))


### Bug Fixes

* ensure cross platform log file path ([#908](https://github.com/y3owk1n/neru/issues/908)) ([4aaf9df](https://github.com/y3owk1n/neru/commit/4aaf9df1f324122dfc6a304e0e2e66cc99c36cb1))
* **hints:** validate and dedupe hint characters ([#916](https://github.com/y3owk1n/neru/issues/916)) ([c3e5169](https://github.com/y3owk1n/neru/commit/c3e5169894f47f46e62de2bced053c394bb507ce))
* **linux:** ensure `devbox` works with proper `png-config` initialisation ([8b5df46](https://github.com/y3owk1n/neru/commit/8b5df462410bdfc53da435ed780814a7a895fe04))
* properly resolve keyboard layouts on layout switch ([#907](https://github.com/y3owk1n/neru/issues/907)) ([b9e4c6f](https://github.com/y3owk1n/neru/commit/b9e4c6f6a5f61aab6ed9195b5b80aee66179fc83))


### Documentation

* **config:** add PWA related docs ([#917](https://github.com/y3owk1n/neru/issues/917)) ([3904ea0](https://github.com/y3owk1n/neru/commit/3904ea0a6d1b588722e21434cdbf8965ece680d0))
* **config:** clarify more about keyboard layout ([#905](https://github.com/y3owk1n/neru/issues/905)) ([d9b3c90](https://github.com/y3owk1n/neru/commit/d9b3c90311f83d340dea5a646e01419bf3a9278f))

## [1.43.0](https://github.com/y3owk1n/neru/compare/v1.42.0...v1.43.0) (2026-06-05)


### Features

* **cli:** add `focus_window` action to cycle window on active space ([#884](https://github.com/y3owk1n/neru/issues/884)) ([ead9855](https://github.com/y3owk1n/neru/commit/ead9855afc0fbdba4395e54081b5e703a88f5755))
* **cli:** add action to move focused window to a workspace ([#895](https://github.com/y3owk1n/neru/issues/895)) ([245cfc6](https://github.com/y3owk1n/neru/commit/245cfc60ecbce6fa62427346bccbec8b79752013))
* **cli:** add action to switch native workspace by index ([#894](https://github.com/y3owk1n/neru/issues/894)) ([1eb97a5](https://github.com/y3owk1n/neru/commit/1eb97a58d2c4730c5ab1caa6b309605509270cc9))
* **config,hotkey,cli:** make `exec` shell configurable ([#890](https://github.com/y3owk1n/neru/issues/890)) ([d07ce38](https://github.com/y3owk1n/neru/commit/d07ce383d941a40a39ca8648f98da10ac6a2297c))
* **default-config:** promote 3x3 recursive grid to default grid ([#882](https://github.com/y3owk1n/neru/issues/882)) ([3e0e581](https://github.com/y3owk1n/neru/commit/3e0e58156b84ba08ae991ab459ef2b601d2da79e))
* **scroll,systray,cli:** add `invert_scroll` for direction inversion ([#883](https://github.com/y3owk1n/neru/issues/883)) ([e7d622b](https://github.com/y3owk1n/neru/commit/e7d622bb36bd6accdb82d332b78bce94ca198607))


### Bug Fixes

* **overlay,indicator:** revert [#832](https://github.com/y3owk1n/neru/issues/832) optimisation that causes regression ([#887](https://github.com/y3owk1n/neru/issues/887)) ([1ade137](https://github.com/y3owk1n/neru/commit/1ade1373f992a769cc83ae542c1359b2f14f3222))
* **overlay:** use dispatch_sync with main thread check for window destruction ([#888](https://github.com/y3owk1n/neru/issues/888)) ([115c27a](https://github.com/y3owk1n/neru/commit/115c27a9eee9f92a81ea01f6e94d0498bd2635b4))
* prevent memory leak during window space transitions ([#896](https://github.com/y3owk1n/neru/issues/896)) ([dc3e284](https://github.com/y3owk1n/neru/commit/dc3e28431062cd7dfd9c198a91e09be3f78e4812))


### Performance Improvements

* **overlay,indicator:** dynamically size indicator badge to save memory ([#893](https://github.com/y3owk1n/neru/issues/893)) ([e38e5ef](https://github.com/y3owk1n/neru/commit/e38e5ef9e5b482339769b9d8af35d88c5f8b395b))


### Documentation

* add disclaimer on `space` and `move_window_to_space` implementation ([#897](https://github.com/y3owk1n/neru/issues/897)) ([10304e4](https://github.com/y3owk1n/neru/commit/10304e42664c09d0420a083921692fff754605d1))
* update installation requirement for macOS to be 14.0 sonoma or later ([1f86955](https://github.com/y3owk1n/neru/commit/1f8695582db9708cb04654aadd32fccb355c74f3))

## [1.42.0](https://github.com/y3owk1n/neru/compare/v1.41.0...v1.42.0) (2026-05-30)


### Features

* add cobra generated man pages ([#876](https://github.com/y3owk1n/neru/issues/876)) ([aa20dc9](https://github.com/y3owk1n/neru/commit/aa20dc95ff3ff275af0969bc224cab2dbc7f00c7))


### Bug Fixes

* ensure screen capture permission flow consistency ([#875](https://github.com/y3owk1n/neru/issues/875)) ([920d85d](https://github.com/y3owk1n/neru/commit/920d85d587dfb1a3df2d4e961125505033b9f0d6))
* **hotkeys:** ensure consistent initialdelay with interval for repeat ([#872](https://github.com/y3owk1n/neru/issues/872)) ([caf1177](https://github.com/y3owk1n/neru/commit/caf1177294f6e57c4e6118db92bdef865e4a23ee))


### Documentation

* **installation:** add nightly homebrew `install` and `upgrade` guide ([#878](https://github.com/y3owk1n/neru/issues/878)) ([40dfe49](https://github.com/y3owk1n/neru/commit/40dfe49944022f3524660e9410f8eb7a723811d8))
* make documenation richer for cli for better man generation ([#879](https://github.com/y3owk1n/neru/issues/879)) ([ddcd631](https://github.com/y3owk1n/neru/commit/ddcd63117f1ceaf9a0efed7c729919f2a0ff82bb))

## [1.41.0](https://github.com/y3owk1n/neru/compare/v1.40.1...v1.41.0) (2026-05-28)


### Features

* **hints,vision:** make vision options fully configurable ([#869](https://github.com/y3owk1n/neru/issues/869)) ([68c590f](https://github.com/y3owk1n/neru/commit/68c590fb9389f9f63235fbe1ad33e356e8288cf9))
* **hints:** add `vision` detection strategy ([#867](https://github.com/y3owk1n/neru/issues/867)) ([6fe14f4](https://github.com/y3owk1n/neru/commit/6fe14f45568a3232cfa2d46c054a0788380878a3))


### Bug Fixes

* **hints,vision:** use `ScreenCaptureKit` for modern macOS ([#868](https://github.com/y3owk1n/neru/issues/868)) ([785f95b](https://github.com/y3owk1n/neru/commit/785f95b8fd65c64b93908cd93a4e7aae1f0fc148))
* reduce log noise and remove `structured_logging` config option ([#864](https://github.com/y3owk1n/neru/issues/864)) ([ebadd9b](https://github.com/y3owk1n/neru/commit/ebadd9b127c6e2cbe682d41e9d75b6c755236b7a))
* show `output` in log when `exec` failes in hotkey ([#866](https://github.com/y3owk1n/neru/issues/866)) ([4aa3b95](https://github.com/y3owk1n/neru/commit/4aa3b95c38e799fe5709ee58d2c7abb6e1af2610))

## [1.40.1](https://github.com/y3owk1n/neru/compare/v1.40.0...v1.40.1) (2026-05-26)


### Bug Fixes

* retrigger github action due to outage during v1.40 release ([8f4800e](https://github.com/y3owk1n/neru/commit/8f4800e53ae99c99a143f1b9c0ce096d26ab4f5b))

## [1.40.0](https://github.com/y3owk1n/neru/compare/v1.39.0...v1.40.0) (2026-05-26)


### Features

* **scroll:** add similar `<mode>.app_configs` with overridables ([#849](https://github.com/y3owk1n/neru/issues/849)) ([1b0de2e](https://github.com/y3owk1n/neru/commit/1b0de2e1ae21a52c8088c0f4747c06894b26e638))


### Bug Fixes

* **cli:** expose missing `--role` and `--text` flag on cli ([#846](https://github.com/y3owk1n/neru/issues/846)) ([a5e61a8](https://github.com/y3owk1n/neru/commit/a5e61a835d1184638e6d4b27d39d3393d3e30ae7))
* **darwin:** harden CGo callback singletons with generation-stamped slots ([#862](https://github.com/y3owk1n/neru/issues/862)) ([0ec420a](https://github.com/y3owk1n/neru/commit/0ec420aaa9e24373fe017a9c9b5215b6a2e0b834))
* **darwin:** protect clickState `performLeftClickAtPosition` ([#853](https://github.com/y3owk1n/neru/issues/853)) ([a8bdc48](https://github.com/y3owk1n/neru/commit/a8bdc482c5f37847520a476be6cc7bb38fdfabfb))
* **linux,overlay,wayland:** add `MAP_FAILED` check after mmap in overlay buffer setup ([9ebd520](https://github.com/y3owk1n/neru/commit/9ebd52035dd14ed9fceccb73fd4d930eb1d4bf03))
* **linux,overlay,wayland:** add `xkb_state_unref` and `xkb_context_unref` to overlay destroy ([9ebd520](https://github.com/y3owk1n/neru/commit/9ebd52035dd14ed9fceccb73fd4d930eb1d4bf03))
* **linux,overlay,wayland:** embed key ring in `NeruWaylandOverlay` instead of file-scope singleton ([9ebd520](https://github.com/y3owk1n/neru/commit/9ebd52035dd14ed9fceccb73fd4d930eb1d4bf03))
* **linux,overlay,x11:** add null-check after calloc in `x11_overlay_new` ([9ebd520](https://github.com/y3owk1n/neru/commit/9ebd52035dd14ed9fceccb73fd4d930eb1d4bf03))
* **linux,overlay:** close keymap fd outside format check to prevent leak ([9ebd520](https://github.com/y3owk1n/neru/commit/9ebd52035dd14ed9fceccb73fd4d930eb1d4bf03))
* **linux,scroll:** ensure `__keyup_<key>` on release just like darwin variant ([9ebd520](https://github.com/y3owk1n/neru/commit/9ebd52035dd14ed9fceccb73fd4d930eb1d4bf03))
* prevent goroutine leak on context cancellation in `processClickableNodesConcurrent` ([#852](https://github.com/y3owk1n/neru/issues/852)) ([f76b4a7](https://github.com/y3owk1n/neru/commit/f76b4a727092c5f9c52ccff1c1ba1bc7da812506))
* rename variable to ctx to avoid package shadowing ([#851](https://github.com/y3owk1n/neru/issues/851)) ([cabc51d](https://github.com/y3owk1n/neru/commit/cabc51da66415d3bdd712ac0e90a8b78baedf3aa))


### Performance Improvements

* **darwin:** replace layout map init busy-wait with NSCondition ([#856](https://github.com/y3owk1n/neru/issues/856)) ([4cffc9a](https://github.com/y3owk1n/neru/commit/4cffc9af018122ab98a07bfa691a326066c6a390))


### Documentation

* better and concise write-ups for docs ([#848](https://github.com/y3owk1n/neru/issues/848)) ([452785d](https://github.com/y3owk1n/neru/commit/452785ddec0edc0d667aa6ddc009e9b1e25289ff))

## [1.39.0](https://github.com/y3owk1n/neru/compare/v1.38.1...v1.39.0) (2026-05-23)


### Features

* **hints:** configurable visibility check for noise reduction ([#844](https://github.com/y3owk1n/neru/issues/844)) ([48b3ff7](https://github.com/y3owk1n/neru/commit/48b3ff739f2c4919ec62fc4e4be1c14efe68dd50))
* **hints:** mission control notifications and actions ([#842](https://github.com/y3owk1n/neru/issues/842)) ([2218dd2](https://github.com/y3owk1n/neru/commit/2218dd232adfdfbe8ae9787e1c99c92b023aca2f))


### Bug Fixes

* **hints:** ensure ctx cancellation for chaining calls ([#839](https://github.com/y3owk1n/neru/issues/839)) ([c413124](https://github.com/y3owk1n/neru/commit/c413124826801a38c7b51344389d2e8d9a04a548))
* **hints:** reverse hints label to prevent prefix cluster ([#845](https://github.com/y3owk1n/neru/issues/845)) ([7781e24](https://github.com/y3owk1n/neru/commit/7781e24b915951e3f54202d813fac1c4f7ea9a2c))
* preserve mode flags on mode refresh ([#843](https://github.com/y3owk1n/neru/issues/843)) ([5e63847](https://github.com/y3owk1n/neru/commit/5e6384745bf5b59bd443c3b8517f38973aa22d95))


### Performance Improvements

* **hints:** skip AX hit tests for webkit apps ([#841](https://github.com/y3owk1n/neru/issues/841)) ([3646c88](https://github.com/y3owk1n/neru/commit/3646c887fdcc7d8f91cff0be8608b340fcda057f))

## [1.38.1](https://github.com/y3owk1n/neru/compare/v1.38.0...v1.38.1) (2026-05-21)


### Bug Fixes

* ensure retry to set electron and chromium attrs ([#834](https://github.com/y3owk1n/neru/issues/834)) ([a4f4047](https://github.com/y3owk1n/neru/commit/a4f4047fe856694a88f596c291b1695515ff3f53))
* **overlay:** ensure modes overlay resized properly before showing ([#835](https://github.com/y3owk1n/neru/issues/835)) ([9d77d15](https://github.com/y3owk1n/neru/commit/9d77d154da6511267a0bb89588d44736c56060a0))
* resolve memory leaks in animations, overlays and indicators ([#831](https://github.com/y3owk1n/neru/issues/831)) ([09181b1](https://github.com/y3owk1n/neru/commit/09181b1041fcfac06ab260b5873432ca5f1cd632))


### Performance Improvements

* eliminate thread explosion ([#829](https://github.com/y3owk1n/neru/issues/829)) ([052418b](https://github.com/y3owk1n/neru/commit/052418be454117a6fa11f56eeda9b5aef7f5902d))
* **hints:** early exit on out of bounds child on chromium or electron ([#836](https://github.com/y3owk1n/neru/issues/836)) ([cc39c82](https://github.com/y3owk1n/neru/commit/cc39c82953ae5caa1bfa1007cc047f8956260b80))
* **hints:** optimize hint generation and filtering performance ([#833](https://github.com/y3owk1n/neru/issues/833)) ([6818af6](https://github.com/y3owk1n/neru/commit/6818af663fed877687d50047b1fda6562911c982))
* optimize overlays memory usage ([#832](https://github.com/y3owk1n/neru/issues/832)) ([8e85dfe](https://github.com/y3owk1n/neru/commit/8e85dfe3b5c17911f6b809fed351e34fd0d4da20))

## [1.38.0](https://github.com/y3owk1n/neru/compare/v1.37.0...v1.38.0) (2026-05-19)


### Features

* **hints:** add `AXGenericElement` to default clickable role ([#810](https://github.com/y3owk1n/neru/issues/810)) ([f7196c7](https://github.com/y3owk1n/neru/commit/f7196c7149df2d0d11b1701a026f5423cfe6991f))
* **hints:** add neru own bundle to menubar targets ([#802](https://github.com/y3owk1n/neru/issues/802)) ([df4c515](https://github.com/y3owk1n/neru/commit/df4c51507b5e652b8b52f796ace7634db068fa41))
* **hints:** add support for screen capture thumbnail ([#800](https://github.com/y3owk1n/neru/issues/800)) ([1c2146c](https://github.com/y3owk1n/neru/commit/1c2146cbd91f807703f30996f1dc3f16070e5d16))
* **hotkey:** repeat global hotkey actions while held automatically ([#817](https://github.com/y3owk1n/neru/issues/817)) ([1e0429e](https://github.com/y3owk1n/neru/commit/1e0429ef44fe069aab26ca420a3df1ea3af554ef))
* **scroll,cli:** add `--steps` flag for overrides ([#824](https://github.com/y3owk1n/neru/issues/824)) ([e5cee80](https://github.com/y3owk1n/neru/commit/e5cee80e685728dcacb4b942418706d51f9e11ac))


### Bug Fixes

* **hints:** add explicit `includeOutOfBounds` ([#813](https://github.com/y3owk1n/neru/issues/813)) ([b55ec1d](https://github.com/y3owk1n/neru/commit/b55ec1d64db3de51e013efdb1fce6fe01d781d2c))
* **hints:** add popovers, sheets and menus into interactive leaf elements ([#805](https://github.com/y3owk1n/neru/issues/805)) ([582523b](https://github.com/y3owk1n/neru/commit/582523be4027f3c9591f8682f1b2c2e2d563ec5f))
* **hints:** allow links in textarea ([#828](https://github.com/y3owk1n/neru/issues/828)) ([6c2c919](https://github.com/y3owk1n/neru/commit/6c2c919b9a3675062253659f2d981610e9b5d901))
* **hints:** better clickaction heuristic detection ([#812](https://github.com/y3owk1n/neru/issues/812)) ([8ec5b1b](https://github.com/y3owk1n/neru/commit/8ec5b1b679417b3bc5277dd48f463b21fc8da9bd))
* **hints:** better widget detection ([#814](https://github.com/y3owk1n/neru/issues/814)) ([9bd59cd](https://github.com/y3owk1n/neru/commit/9bd59cd59e6f45436e0ca4dfa8cda1bbe6f5c1e1))
* **hints:** eliminate hidden elements and simplify filtering ([#821](https://github.com/y3owk1n/neru/issues/821)) ([fc57e51](https://github.com/y3owk1n/neru/commit/fc57e516f9a336ce3d94165cfc23ddc74ade3e34))
* **hints:** ensure menubar elements include out of bounds ([#815](https://github.com/y3owk1n/neru/issues/815)) ([4a147b3](https://github.com/y3owk1n/neru/commit/4a147b33309123370f5aa08ad8f5e8fdeb549ed4))
* **hints:** filter zero-sized elements during tree build ([#825](https://github.com/y3owk1n/neru/issues/825)) ([7853065](https://github.com/y3owk1n/neru/commit/7853065afd3c78115e8f8e201c88139e6c5c98a8))
* **hints:** improve mission control detection ([#807](https://github.com/y3owk1n/neru/issues/807)) ([5ae21e2](https://github.com/y3owk1n/neru/commit/5ae21e2e9b7c04e77d83a30d5aefb5d78fca3f83))
* **hints:** improve notification center hints ([#808](https://github.com/y3owk1n/neru/issues/808)) ([01a670a](https://github.com/y3owk1n/neru/commit/01a670a8dc1150b67dae627a699b9c5cc6bb2a9f))
* **hotkey:** eliminate initial repeat delay for held-key actions ([#819](https://github.com/y3owk1n/neru/issues/819)) ([ad88403](https://github.com/y3owk1n/neru/commit/ad884032e4b97d3fc2137c1ee662bc3f520816c6))


### Performance Improvements

* **hints:** add `max_parallel_depth` option and bump to 10 ([#826](https://github.com/y3owk1n/neru/issues/826)) ([d62d723](https://github.com/y3owk1n/neru/commit/d62d723663aa82f2d323a295e9a8f7f429f150ec))
* **hints:** faster hints activation ([#822](https://github.com/y3owk1n/neru/issues/822)) ([0f1afcb](https://github.com/y3owk1n/neru/commit/0f1afcb1a7e44bce4d9f60238ecbc0465ae43e0c))
* **hints:** improve hint visibility checking ([#818](https://github.com/y3owk1n/neru/issues/818)) ([f2be692](https://github.com/y3owk1n/neru/commit/f2be692f37567041292b44f4935f2afac67d3134))
* **hints:** more parallelizing for element collection ([#803](https://github.com/y3owk1n/neru/issues/803)) ([3d9480e](https://github.com/y3owk1n/neru/commit/3d9480efd45690525e763229f808e1c51784decb))
* **hints:** optimise AX API calls ([#804](https://github.com/y3owk1n/neru/issues/804)) ([a8476d3](https://github.com/y3owk1n/neru/commit/a8476d3b2ec9f363e7d0cccdae533db032d03d59))
* **hints:** reduce AX roundtrips plus parallel tree workers ([#827](https://github.com/y3owk1n/neru/issues/827)) ([82e0629](https://github.com/y3owk1n/neru/commit/82e06297c12e791907507033d299d061592476e7))

## [1.37.0](https://github.com/y3owk1n/neru/compare/v1.36.0...v1.37.0) (2026-05-13)


### Features

* add mouse action indicator ([#791](https://github.com/y3owk1n/neru/issues/791)) ([ae285d2](https://github.com/y3owk1n/neru/commit/ae285d2a5f3c97bc1357e6eb40b339b7fe2f4d75))
* **hints:** add boundary highlights for targeted elements ([#793](https://github.com/y3owk1n/neru/issues/793)) ([8d05247](https://github.com/y3owk1n/neru/commit/8d0524775ecf027fc0ac8cb8b35f56f7136c57a4))
* **hints:** add native PIP support for mac ([#795](https://github.com/y3owk1n/neru/issues/795)) ([0651fee](https://github.com/y3owk1n/neru/commit/0651fee44518d4f680ecf0795625044c1d7a1e94))
* **hints:** add simple hints placement customisation ([#797](https://github.com/y3owk1n/neru/issues/797)) ([48de8a8](https://github.com/y3owk1n/neru/commit/48de8a8c10a0e498e4ea3de1e54214d2f14c8472))


### Bug Fixes

* **config:** remove default launcher keybinds if mode is disabled ([#788](https://github.com/y3owk1n/neru/issues/788)) ([68040c4](https://github.com/y3owk1n/neru/commit/68040c40016ba41d16fc81f7781ba4ac4b8eec89))
* **hints:** add capability to search text on subtree ([#792](https://github.com/y3owk1n/neru/issues/792)) ([f694847](https://github.com/y3owk1n/neru/commit/f694847c6cd4521768e651176628aeab502bec05))
* **hints:** cap hint generation when elements exceed key combinations ([#794](https://github.com/y3owk1n/neru/issues/794)) ([0305936](https://github.com/y3owk1n/neru/commit/0305936750a97c67d4432616f1ee5932aae60f54))


### Performance Improvements

* **hints:** reduce AX work during hints activation ([#796](https://github.com/y3owk1n/neru/issues/796)) ([3240e0f](https://github.com/y3owk1n/neru/commit/3240e0f9d025e090e7412f282b3c99b2a5b6b8c8))

## [1.36.0](https://github.com/y3owk1n/neru/compare/v1.35.0...v1.36.0) (2026-05-10)


### Features

* add smooth scroll animation ([#779](https://github.com/y3owk1n/neru/issues/779)) ([7050362](https://github.com/y3owk1n/neru/commit/7050362971ed207638fe2a71274ce49e44ada771))
* **hints,action:** add `cycle_hint` action ([#783](https://github.com/y3owk1n/neru/issues/783)) ([aff245b](https://github.com/y3owk1n/neru/commit/aff245ba0e3ed4e059d52c3d668610f74a2769ec))
* **hints,cli:** add `--search` flag to show search input upon activation ([#785](https://github.com/y3owk1n/neru/issues/785)) ([cc14b02](https://github.com/y3owk1n/neru/commit/cc14b02b07f8de3b4337705cfe3689c12e25e7c1))
* **hints:** add `--role` and `--text` filter flags ([#772](https://github.com/y3owk1n/neru/issues/772)) ([142940f](https://github.com/y3owk1n/neru/commit/142940f3121bc5e472095617686a61f0361e500c))
* **hints:** add `search` capability similar to homerow ([#784](https://github.com/y3owk1n/neru/issues/784)) ([bdb1046](https://github.com/y3owk1n/neru/commit/bdb1046f62ae8bbda343b29433e37a9748b44ef3))
* **hints:** add native IME text input session plus improvements ([#786](https://github.com/y3owk1n/neru/issues/786)) ([a226c54](https://github.com/y3owk1n/neru/commit/a226c54a9f76d9d21fb957009ee7721471e679b0))


### Bug Fixes

* **cli:** properly support comma-separated values for `--role` and `--text` flags ([#773](https://github.com/y3owk1n/neru/issues/773)) ([0b6b338](https://github.com/y3owk1n/neru/commit/0b6b33843867fc0c26aaf2fe65900a312ff4830b))
* **config:** replace default launcher hotkeys on rebind ([#778](https://github.com/y3owk1n/neru/issues/778)) ([7486c19](https://github.com/y3owk1n/neru/commit/7486c19b1e34e13f8351bb577e48dfc36142ee42))
* **hints:** ensure menubar item adhere to strictFiltering ([#767](https://github.com/y3owk1n/neru/issues/767)) ([41e9ba8](https://github.com/y3owk1n/neru/commit/41e9ba86e997ab6abac3f0a84172cfb0e2168038))
* **hints:** include `AXPopover` windows ([#769](https://github.com/y3owk1n/neru/issues/769)) ([7cc4b28](https://github.com/y3owk1n/neru/commit/7cc4b28ee7997fb884bad954c72b99dc5296f01a))
* **hints:** remove `AXTextField` from leaf roles so that finder search works ([#770](https://github.com/y3owk1n/neru/issues/770)) ([7ebaa82](https://github.com/y3owk1n/neru/commit/7ebaa8235640ace43fe8607ad41aa909caa4283b))
* **linux,wayland:** do not fallback evdev on first grab fail, try others ([#781](https://github.com/y3owk1n/neru/issues/781)) ([83bb7d7](https://github.com/y3owk1n/neru/commit/83bb7d7d2473488096d90ae3f2676eb200d5968d))
* **linux,wayland:** explicitly enable keyboard interactivity on overlay when evdev fallback ([#780](https://github.com/y3owk1n/neru/issues/780)) ([732f876](https://github.com/y3owk1n/neru/commit/732f876835e613aa491e6e0c722f4052e7941529))
* **linux,wlroots:** filter out uinput virtual keyboard devices from evdev capture ([#776](https://github.com/y3owk1n/neru/issues/776)) ([4850af2](https://github.com/y3owk1n/neru/commit/4850af2a905fd540c59b9f652beb78f9660ece15))

## [1.35.0](https://github.com/y3owk1n/neru/compare/v1.34.0...v1.35.0) (2026-05-06)


### Features

* add `sleep` action for reliability ([#761](https://github.com/y3owk1n/neru/issues/761)) ([f55ab47](https://github.com/y3owk1n/neru/commit/f55ab47e3bde715cc8c84730abd527819d2e3e83))
* add action feed key passthrough cli command ([#759](https://github.com/y3owk1n/neru/issues/759)) ([f041f13](https://github.com/y3owk1n/neru/commit/f041f13c5c88bb54cbdc2fe5beadb2b7dfa39370))
* **cli:** add `--window` flag for `move_mouse` command ([#765](https://github.com/y3owk1n/neru/issues/765)) ([610a80b](https://github.com/y3owk1n/neru/commit/610a80bdd4141c06afc28f2876b2c329603e1ae0))
* **grid,recursive_grid:** add `app_configs.hotkey` overrides ([#763](https://github.com/y3owk1n/neru/issues/763)) ([1bbedb5](https://github.com/y3owk1n/neru/commit/1bbedb594f41917bb3374d0e7ae67a39c2fa6414))


### Bug Fixes

* allow macOS notification prompts ([#753](https://github.com/y3owk1n/neru/issues/753)) ([a593a24](https://github.com/y3owk1n/neru/commit/a593a244e47415b909419cc838e5903b683df672))
* always run alert UI regardless of binary or bundle ([#756](https://github.com/y3owk1n/neru/issues/756)) ([36ee674](https://github.com/y3owk1n/neru/commit/36ee67484caf6985edf2b3dcce82a0f9d439c4be))
* **cli,feed:** preserve uppercase letters in action `feed` ([#762](https://github.com/y3owk1n/neru/issues/762)) ([aeba2bb](https://github.com/y3owk1n/neru/commit/aeba2bbb32abe5e1b93a97ebd3af0f2f390e50a4))
* ditch `open` and purely run the binary for services ([#755](https://github.com/y3owk1n/neru/issues/755)) ([1f9bd4e](https://github.com/y3owk1n/neru/commit/1f9bd4e1fce00399e27fb58e2719d8284bb23933))
* ensure eventtap and passthrough blacklist resolves the same ([#754](https://github.com/y3owk1n/neru/issues/754)) ([c1c7776](https://github.com/y3owk1n/neru/commit/c1c7776ce48067193661ad3cac1e67fb7210b156))
* ensure global hotkeys are canonicalized before event tap registration ([#752](https://github.com/y3owk1n/neru/issues/752)) ([6134d00](https://github.com/y3owk1n/neru/commit/6134d00f2f17e31d577217afbf53c9bf6ac7cb99))
* strict filtering for Chromium/Electron apps ([#749](https://github.com/y3owk1n/neru/issues/749)) ([e53fea7](https://github.com/y3owk1n/neru/commit/e53fea757fe87cd2543dc855694fd548cc1eb038))


### Documentation

* **tips:** add snippet to `move window` to another native space on macOS ([346f892](https://github.com/y3owk1n/neru/commit/346f892fece853bc2b2d1a00a34b2d5752798c9c))

## [1.34.0](https://github.com/y3owk1n/neru/compare/v1.33.0...v1.34.0) (2026-05-02)


### Features

* prompt for macOS accessibility permission on startup ([#742](https://github.com/y3owk1n/neru/issues/742)) ([2281b39](https://github.com/y3owk1n/neru/commit/2281b39f83fa0dcf185daf492df07d3a7a020aba))


### Bug Fixes

* use proper cert for adhoc code signing ([#738](https://github.com/y3owk1n/neru/issues/738)) ([3789ac6](https://github.com/y3owk1n/neru/commit/3789ac6c7445f64054a8296881491cde0942d5e9))


### Performance Improvements

* batch `AXUIElementCopyMultipleAttributeValues` ([#743](https://github.com/y3owk1n/neru/issues/743)) ([81fb53e](https://github.com/y3owk1n/neru/commit/81fb53e2ffced49ed46280f797ca5e02cf617cfe))


### Documentation

* add missing `hints.app_configs` section ([#744](https://github.com/y3owk1n/neru/issues/744)) ([636ac94](https://github.com/y3owk1n/neru/commit/636ac94ee5a7e5410d2e799f50ea443e0b889cbb))

## [1.33.0](https://github.com/y3owk1n/neru/compare/v1.32.0...v1.33.0) (2026-05-01)


### Features

* **linux:** add `uinput` scroll support as first detection layer ([#731](https://github.com/y3owk1n/neru/issues/731)) ([65a9913](https://github.com/y3owk1n/neru/commit/65a99136e3e696eebdf6806a37e7ea021b8ac69c))
* support sticky modifiers on supported linux backends ([#719](https://github.com/y3owk1n/neru/issues/719)) ([957ef8b](https://github.com/y3owk1n/neru/commit/957ef8b71d72116cc15f53e6b0ed3cef82feb099))

## [1.32.0](https://github.com/y3owk1n/neru/compare/v1.31.0...v1.32.0) (2026-04-20)


### Features

* add `super` and `meta` modifier as `cmd` alias ([#703](https://github.com/y3owk1n/neru/issues/703)) ([997e08a](https://github.com/y3owk1n/neru/commit/997e08af4251e95a11e1aaf6cd980402e6960a5b))
* add multi-monitor support ([#704](https://github.com/y3owk1n/neru/issues/704)) ([8316f4f](https://github.com/y3owk1n/neru/commit/8316f4fbc71762728daa356d677765268415fa87))
* add NixOS module and Linux systemd support for home-manager module ([#695](https://github.com/y3owk1n/neru/issues/695)) ([c2da28c](https://github.com/y3owk1n/neru/commit/c2da28c1575dd7098d67af9950bae72e9a267f92))
* initial implementation for `x11` and `wlroots` for wayland ([#694](https://github.com/y3owk1n/neru/issues/694)) ([af4dea7](https://github.com/y3owk1n/neru/commit/af4dea7594ecf849f01959abd34b56fca2d5237d))
* **move_monitor:** consolidate monitor movement and actions ([#706](https://github.com/y3owk1n/neru/issues/706)) ([9088c57](https://github.com/y3owk1n/neru/commit/9088c572aa96828e8387faecbbfad2d3703bb274))


### Bug Fixes

* allow single-row and single-column recursive grids ([#684](https://github.com/y3owk1n/neru/issues/684)) ([e9e43e6](https://github.com/y3owk1n/neru/commit/e9e43e662f17cbdd8d579f9aee2e663698ad2aac))
* **cli:** add more profile information to `doctor` command ([#686](https://github.com/y3owk1n/neru/issues/686)) ([83dc84d](https://github.com/y3owk1n/neru/commit/83dc84dd84be35cbb11e45d84e216897bc823733))
* **hints:** guard visible rows lookup against zero-count results ([#689](https://github.com/y3owk1n/neru/issues/689)) ([9f87280](https://github.com/y3owk1n/neru/commit/9f872800b55fee82cd82b30e8150b873ef81738c))
* **hints:** honor app-specific clickable roles during element discovery ([#692](https://github.com/y3owk1n/neru/issues/692)) ([3ab2381](https://github.com/y3owk1n/neru/commit/3ab2381fbd2a85e9a5f6d57272bb36e8d5c7871f))
* **hints:** traverse AXHeading nodes when building the hint tree ([#691](https://github.com/y3owk1n/neru/issues/691)) ([f45689a](https://github.com/y3owk1n/neru/commit/f45689acf184e9387bdaf424a6e8a1603d84d4e7))
* **nix:** add libxi for build input ([bdc47e8](https://github.com/y3owk1n/neru/commit/bdc47e876ac9ff0c2e7de0065c8607dc7d1ced92))
* preserve recursive-grid animation for count-changing layer transitions on macOS ([#682](https://github.com/y3owk1n/neru/issues/682)) ([c720ecc](https://github.com/y3owk1n/neru/commit/c720ecc5b9975b674c31b54a4929eeedca9a3d13))
* split daemon startup by platform plus some shut down fixes ([#693](https://github.com/y3owk1n/neru/issues/693)) ([6315c8a](https://github.com/y3owk1n/neru/commit/6315c8a4ba227e16f2c0f95a71aaba5341189b36))
* **sticky_modifier:** prevent from misfiring on multi-modifier hotkey activation ([#710](https://github.com/y3owk1n/neru/issues/710)) ([f5da80a](https://github.com/y3owk1n/neru/commit/f5da80ae36b023326f4c28739626883d1ced4917))
* use `primary` modifier instead of `cmd` for cross platform ([#701](https://github.com/y3owk1n/neru/issues/701)) ([5e24e4a](https://github.com/y3owk1n/neru/commit/5e24e4a61645a5d076a77e8ed13186a3eb53dedb))


### Documentation

* add missing configurations that should be presented ([#687](https://github.com/y3owk1n/neru/issues/687)) ([994ed70](https://github.com/y3owk1n/neru/commit/994ed70c89ff65af01511e2b6dd06cb9f96490ed))
* remove `trigger` keyword and update home manager setup for linux ([b0190ff](https://github.com/y3owk1n/neru/commit/b0190ffdb1b9e5dc174fa7bdd4bddd1b6ea931e5))

## [1.31.0](https://github.com/y3owk1n/neru/compare/v1.30.0...v1.31.0) (2026-04-04)


### Features

* **config:** add semantic theming and unify overlay color defaults ([#676](https://github.com/y3owk1n/neru/issues/676)) ([0ec0159](https://github.com/y3owk1n/neru/commit/0ec01590df4245bf24b70ecec404e021e50567d0))
* **config:** unify color configuration with light/dark theme support ([#674](https://github.com/y3owk1n/neru/issues/674)) ([20937cd](https://github.com/y3owk1n/neru/commit/20937cd09ce4a7cb1457319f590fbf9ec73f1a85))
* **recursive_grid:** add opt-in native depth transitions/animation ([#678](https://github.com/y3owk1n/neru/issues/678)) ([e1edf43](https://github.com/y3owk1n/neru/commit/e1edf43c944ffbed0789940d9f48cffb469931f8))


### Bug Fixes

* add capability reporting and remove global config access ([#669](https://github.com/y3owk1n/neru/issues/669)) ([239e464](https://github.com/y3owk1n/neru/commit/239e464e737fd4a6eb04a43e069ee4a9183821e4))
* anchor sticky modifiers to virtual cursor in grid modes ([#671](https://github.com/y3owk1n/neru/issues/671)) ([460bb56](https://github.com/y3owk1n/neru/commit/460bb563053c2d5d5766344888606e9ef7b6dadd))
* **config:** add default cursor-follow toggle for grid modes ([#665](https://github.com/y3owk1n/neru/issues/665)) ([14a0f48](https://github.com/y3owk1n/neru/commit/14a0f484e52ac134046c06eb67de9592eb0e1aab))
* **config:** explicitly add "`" in default-config file ([bc909d9](https://github.com/y3owk1n/neru/commit/bc909d9ab10d97e8a390c04cb17f8fcb31c4ffaa))
* **config:** remove `tap_cooldown` field ([78c8c1b](https://github.com/y3owk1n/neru/commit/78c8c1b8953c1e23ba291f0fd753ed063dbd9383))
* **recursive_grid:** ensure move cursor to selection when enable `toggle-cursor-follow-selection` ([#680](https://github.com/y3owk1n/neru/issues/680)) ([d562d67](https://github.com/y3owk1n/neru/commit/d562d67ff030db1268c0aae682b813f9409df999))
* show a lightweight virtual selection pointer in hold mode ([#666](https://github.com/y3owk1n/neru/issues/666)) ([48a1c0e](https://github.com/y3owk1n/neru/commit/48a1c0e4b0b9fffde0c31f02bd8b6b0a0160581e))
* **sticky_modifier:** stabilize activation and chord handling ([#667](https://github.com/y3owk1n/neru/issues/667)) ([18f374c](https://github.com/y3owk1n/neru/commit/18f374c01902781a2d40cf57b47f70d428e00a26))
* treat manual relative mouse moves as selection override ([#663](https://github.com/y3owk1n/neru/issues/663)) ([e3d920f](https://github.com/y3owk1n/neru/commit/e3d920f6269278079c3c08347d429439b23179bc))

## [1.30.0](https://github.com/y3owk1n/neru/compare/v1.29.1...v1.30.0) (2026-03-28)


### Features

* add per-mode custom hotkeys ([#633](https://github.com/y3owk1n/neru/issues/633)) ([c23426b](https://github.com/y3owk1n/neru/commit/c23426be79af5879404945b990a5299a2ce89c55))
* add support for cursor selection mode ([#660](https://github.com/y3owk1n/neru/issues/660)) ([16a7042](https://github.com/y3owk1n/neru/commit/16a70424dc8d2c7708ed7bc4be080f1bf9aee1f8))
* **cli:** add --repeat flag to re-activate mode after action ([#637](https://github.com/y3owk1n/neru/issues/637)) ([24c6ff1](https://github.com/y3owk1n/neru/commit/24c6ff1a2e19b45670f30c1e936f3637ed51ef8b))
* **cli:** add scroll actions ([#635](https://github.com/y3owk1n/neru/issues/635)) ([2e5dc48](https://github.com/y3owk1n/neru/commit/2e5dc48e15b00c529773daba47ee21e5721bbcfb))
* **config:** merge hotkeys and custom_hotkeys on top of defaults instead of replacing ([#647](https://github.com/y3owk1n/neru/issues/647)) ([cc2a6d1](https://github.com/y3owk1n/neru/commit/cc2a6d10eff00d95889cd28850531b5e5f08d5c6))
* **config:** support multiple actions per hotkey binding ([#642](https://github.com/y3owk1n/neru/issues/642)) ([39ed7fa](https://github.com/y3owk1n/neru/commit/39ed7fa4ff612c014939eaaaaf73e56ebb6edae8))
* **hints:** support app-specific hotkey overrides ([#649](https://github.com/y3owk1n/neru/issues/649)) ([e22d3ab](https://github.com/y3owk1n/neru/commit/e22d3abb5712e2dafe65bc01dec91a061ab7455a))
* unify in-mode bindings under custom_hotkeys and remove legacy keybinding fields ([#643](https://github.com/y3owk1n/neru/issues/643)) ([27a7c8b](https://github.com/y3owk1n/neru/commit/27a7c8bcf9a8197d594e640e565f305a1a515b1c))


### Bug Fixes

* apply sticky modifiers to IPC-triggered click actions ([#654](https://github.com/y3owk1n/neru/issues/654)) ([09099a4](https://github.com/y3owk1n/neru/commit/09099a41c3c863436bc451ddff113a219d149359))
* **cli:** rename `restore_cursor` to `restore_cursor_pos` for consistency ([#644](https://github.com/y3owk1n/neru/issues/644)) ([a6044a9](https://github.com/y3owk1n/neru/commit/a6044a9f53979cc0c401619a5914ba8a035b7221))
* **config:** rename `mode.custom_hotkeys` to `mode.hotkeys` for consistency ([#648](https://github.com/y3owk1n/neru/issues/648)) ([ec91ac0](https://github.com/y3owk1n/neru/commit/ec91ac000a1d9fc619b359705475ecc3ba0ae5ed))
* honor recursive-grid repeat for direct actions ([#641](https://github.com/y3owk1n/neru/issues/641)) ([d464d66](https://github.com/y3owk1n/neru/commit/d464d66201043b600bfca3dc1c9afbb746f10c88))
* **sticky_modifier:** auto arm modifier detection after short delay ([#657](https://github.com/y3owk1n/neru/issues/657)) ([3bec95c](https://github.com/y3owk1n/neru/commit/3bec95cd3df28351554424d1f41f93b413901be0))
* **sticky_modifier:** gate auto-arm timer on nav mode with sticky modifiers enabled ([#658](https://github.com/y3owk1n/neru/issues/658)) ([ab8afbd](https://github.com/y3owk1n/neru/commit/ab8afbda321e228314b464b5d687cedb4b5c9f13))


### Documentation

* add `sleep` use cases for clicking and moving cursor ([ca5ba20](https://github.com/y3owk1n/neru/commit/ca5ba20eb64e279fa5fceb926c6d56998f059e42))

## [1.29.1](https://github.com/y3owk1n/neru/compare/v1.29.0...v1.29.1) (2026-03-22)


### Bug Fixes

* **alert:** use UserNotifications framework for alert if possible ([#628](https://github.com/y3owk1n/neru/issues/628)) ([5ebadd0](https://github.com/y3owk1n/neru/commit/5ebadd0d24f5bf6c5e412cbeedaeb99b453bc3f1))
* **nix:** use `open` with flags instead of running the binary in launch agent ([#629](https://github.com/y3owk1n/neru/issues/629)) ([ae635f8](https://github.com/y3owk1n/neru/commit/ae635f82fa1931ab549c5a2d714ff978eed4ae0c))
* **sticky_modifier:** add debounce and cooldown to prevent Karabiner conflicts ([#625](https://github.com/y3owk1n/neru/issues/625)) ([9052dee](https://github.com/y3owk1n/neru/commit/9052dee490f2c20fa250346952df51cd4f5e91c6))
* **sticky_modifier:** emit physical key events when toggled ([#627](https://github.com/y3owk1n/neru/issues/627)) ([1a3ecb1](https://github.com/y3owk1n/neru/commit/1a3ecb168e2a39863249adc9806da455a4f159f9))

## [1.29.0](https://github.com/y3owk1n/neru/compare/v1.28.0...v1.29.0) (2026-03-21)


### Features

* **cli:** add docs command to open version aware docs ([#617](https://github.com/y3owk1n/neru/issues/617)) ([d4e591b](https://github.com/y3owk1n/neru/commit/d4e591ba09299f56399d164207043d8bb4f3df58))
* **scroll:** add action key support to scroll mode ([#616](https://github.com/y3owk1n/neru/issues/616)) ([dc7d7b1](https://github.com/y3owk1n/neru/commit/dc7d7b16942cf64f55d82377bae3335c2d016c72))


### Bug Fixes

* **config:** allow disabling all hotkeys via empty [hotkeys] section ([#611](https://github.com/y3owk1n/neru/issues/611)) ([ced7236](https://github.com/y3owk1n/neru/commit/ced7236e6b5a80ba6a29487c6618d4e0359c2921))
* **config:** remove unnecessary defaults for exclusions ([#612](https://github.com/y3owk1n/neru/issues/612)) ([d38e5c8](https://github.com/y3owk1n/neru/commit/d38e5c8981e759c86fd91f6f93206ddb4e226167))
* **overlay:** make label arrow looking nicer in sizing ([#619](https://github.com/y3owk1n/neru/issues/619)) ([cab1b80](https://github.com/y3owk1n/neru/commit/cab1b80e67849af234a178f98f9230748e2dbc5d))
* rename bundle binary from `Neru` to `neru` ([#621](https://github.com/y3owk1n/neru/issues/621)) ([ee93475](https://github.com/y3owk1n/neru/commit/ee93475f0b1b9e5fbc5d02d7c5121eb2df927c8d))


### Performance Improvements

* **hints:** skip debounce for same-count updates and prevent stale callbacks ([#615](https://github.com/y3owk1n/neru/issues/615)) ([ed1d579](https://github.com/y3owk1n/neru/commit/ed1d579f873deec3cfade1be7df2e9a8683f4838))


### Documentation

* add config showcases to documentation from discussion ([947077c](https://github.com/y3owk1n/neru/commit/947077cfaea3157e326fbe2b3b2298dc16c230a3))
* add homebrew repo link ([d26fd65](https://github.com/y3owk1n/neru/commit/d26fd652e46d1e738458e9a794e9f5afc1c94947))
* add tips & tricks to documentation from discussion ([bcb2301](https://github.com/y3owk1n/neru/commit/bcb2301f04ddd3373595f9ca04c6b1bdc0cc8fb3))
* change INFO to NOTE for proper rendering on github ([e65b497](https://github.com/y3owk1n/neru/commit/e65b497cd41c9ead9019341519f27e91444580fb))
* **cli:** improve readability and add more info ([1f7f571](https://github.com/y3owk1n/neru/commit/1f7f57129be6f4e339de342b756de3711aa6e850))
* **config:** improve readability and add missing configuration keys ([9c48371](https://github.com/y3owk1n/neru/commit/9c48371a01280aee443f6697fbdb426a959d9dc8))

## [1.28.0](https://github.com/y3owk1n/neru/compare/v1.27.1...v1.28.0) (2026-03-18)


### Features

* add config onboarding flow on first launch ([#600](https://github.com/y3owk1n/neru/issues/600)) ([04cae66](https://github.com/y3owk1n/neru/commit/04cae662c853b324896f04c17505961081fd45b6))
* **cli:** add `neru config init` and `neru config validate` commands ([#598](https://github.com/y3owk1n/neru/issues/598)) ([e4b0b91](https://github.com/y3owk1n/neru/commit/e4b0b9169b49075c35419a8f0858e3c3318e31f3))
* **cli:** expand neru doctor into a comprehensive diagnostic tool ([#603](https://github.com/y3owk1n/neru/issues/603)) ([e140297](https://github.com/y3owk1n/neru/commit/e140297d48c08d5859607f4262fbd240aafc7815))


### Bug Fixes

* **cli:** prevent duplicate error messages in CLI commands ([#604](https://github.com/y3owk1n/neru/issues/604)) ([cd7221b](https://github.com/y3owk1n/neru/commit/cd7221b4388dab71405b4f9b7a43f6ba4f92bf49))
* exit on config validation failure instead of silently continuing with defaults ([#601](https://github.com/y3owk1n/neru/issues/601)) ([41dc09d](https://github.com/y3owk1n/neru/commit/41dc09d31b7b372cdd00cf1073d713e20afb5189))
* **hints:** clear accessibility cache before showing hints to prevent stale positions ([#606](https://github.com/y3owk1n/neru/issues/606)) ([31414f2](https://github.com/y3owk1n/neru/commit/31414f2f7077c248c182f82d18bd1a825b06cdd6))

## [1.27.1](https://github.com/y3owk1n/neru/compare/v1.27.0...v1.27.1) (2026-03-16)


### Bug Fixes

* **scroll:** remove `ctrl` for pageup and pagedown in default config ([#596](https://github.com/y3owk1n/neru/issues/596)) ([02be302](https://github.com/y3owk1n/neru/commit/02be30292b3dc75bc8c98f792c7237210ad16e4d))
* **sticky_modifier:** add tap duration threshold for sticky modifier toggle ([#594](https://github.com/y3owk1n/neru/issues/594)) ([4aba731](https://github.com/y3owk1n/neru/commit/4aba731908146d1cbbb22d573dc5a90ff999683c))
* support simultaneous modifier key taps for sticky modifiers ([#592](https://github.com/y3owk1n/neru/issues/592)) ([c902db8](https://github.com/y3owk1n/neru/commit/c902db834d5c17b5efe2345eeaa7e6ce481e6e0a))

## [1.27.0](https://github.com/y3owk1n/neru/compare/v1.26.0...v1.27.0) (2026-03-15)


### Features

* **action:** add `--monitor` flag to move_mouse `--center` for multi-monitor support ([#579](https://github.com/y3owk1n/neru/issues/579)) ([a2c34fb](https://github.com/y3owk1n/neru/commit/a2c34fbce06b7bfd3dda29c65ffc82e0c1907019))
* **action:** support `--modifier` flag ([#581](https://github.com/y3owk1n/neru/issues/581)) ([f51c379](https://github.com/y3owk1n/neru/commit/f51c379a9ab66373046245ddef2ad8035a564968))
* add modifier+action workflow for modes ([#586](https://github.com/y3owk1n/neru/issues/586)) ([16a2e71](https://github.com/y3owk1n/neru/commit/16a2e71994d2cc49af321fcbd434088a8fb83540))
* **hotkeys:** add support for left/right-prefixed modifiers ([#582](https://github.com/y3owk1n/neru/issues/582)) ([9914ec8](https://github.com/y3owk1n/neru/commit/9914ec8eaa1af044d4bddfd81c99ba82409218f4))
* **passthrough:** add `should_exit_after_passthrough` option ([#575](https://github.com/y3owk1n/neru/issues/575)) ([4f386c9](https://github.com/y3owk1n/neru/commit/4f386c97c20b8a0444585fab4da610a5c19b03dc))


### Bug Fixes

* **ipc:** replace static ProtocolVersion with build version validation ([#583](https://github.com/y3owk1n/neru/issues/583)) ([d9f4ba1](https://github.com/y3owk1n/neru/commit/d9f4ba148185f46f809b6dcdfc1231883de880a6))
* make smooth cursor animation non blocking ([#580](https://github.com/y3owk1n/neru/issues/580)) ([cd818ba](https://github.com/y3owk1n/neru/commit/cd818ba218c5b6692e775f0d610ea2a2d2de6193))
* normalize key aliases (enter, backspace, esc) in modifier combo bindings ([#588](https://github.com/y3owk1n/neru/issues/588)) ([140cc31](https://github.com/y3owk1n/neru/commit/140cc310f96a5e572f46a108d4f5f307dbc92339))
* **recursive_grid:** ensure to normalise `keyToCell` ([#565](https://github.com/y3owk1n/neru/issues/565)) ([0f531dc](https://github.com/y3owk1n/neru/commit/0f531dc1547d5cd105489491e7a816f41dd4c03c))
* **recursive_grid:** make autohide preview multiplier configurable ([#573](https://github.com/y3owk1n/neru/issues/573)) ([a26acf4](https://github.com/y3owk1n/neru/commit/a26acf494e8ea08178a489da5bf55c7a0db173b2))
* **sticky_modifier:** cancel pending modifier toggle on passthrough events ([#589](https://github.com/y3owk1n/neru/issues/589)) ([2f3406c](https://github.com/y3owk1n/neru/commit/2f3406c6c0e44de9b23ad99670db94e020676fed))


### Documentation

* update docs and stuffs for info and reading ([#568](https://github.com/y3owk1n/neru/issues/568)) ([e0de417](https://github.com/y3owk1n/neru/commit/e0de41706b8fac547751db1bf34d6e2a444baa4a))

## [1.26.0](https://github.com/y3owk1n/neru/compare/v1.25.0...v1.26.0) (2026-03-11)


### Features

* add app icon with brand new systray icon ([#546](https://github.com/y3owk1n/neru/issues/546)) ([be8a856](https://github.com/y3owk1n/neru/commit/be8a856cf4aa3bce16dec5315a17292a6d299cf6))
* **mode_indicator:** customisable text and mode respective colors ([#549](https://github.com/y3owk1n/neru/issues/549)) ([357f9ca](https://github.com/y3owk1n/neru/commit/357f9ca1de5eacfaf9bfcb1c7c93fd8f97de753e))
* **passthrough:** refresh hints mode after modifier shortcut passes through to OS ([#551](https://github.com/y3owk1n/neru/issues/551)) ([31ba19b](https://github.com/y3owk1n/neru/commit/31ba19b08da94ac74619c1bee96fd2d3e5dae50f))
* **recursive-grid:** add sub-key preview mini-grid inside each cell ([#540](https://github.com/y3owk1n/neru/issues/540)) ([19349ea](https://github.com/y3owk1n/neru/commit/19349ea4c4bea6d2a208e2e3e610cf4bc23c8fc4))
* **recursive-grid:** support individual layer customisation for cols, row, keys ([#554](https://github.com/y3owk1n/neru/issues/554)) ([75cff13](https://github.com/y3owk1n/neru/commit/75cff13eb1416a4b089a7b1e7247dc50315fe848))
* support `passthrough` unbounded keys to the OS ([#541](https://github.com/y3owk1n/neru/issues/541)) ([47db376](https://github.com/y3owk1n/neru/commit/47db376d86fa24544b469b12dcbe78ed0614ca6a))
* support mode specific `exit_keys` that merges with the global `exit_keys` ([#543](https://github.com/y3owk1n/neru/issues/543)) ([1eaed7f](https://github.com/y3owk1n/neru/commit/1eaed7f782fd00a283b4bcaa8b92befbbc85c4c7))


### Bug Fixes

* **build:** ad-hoc codesign app bundle in justfile, CI release workflow and nix ([#547](https://github.com/y3owk1n/neru/issues/547)) ([da3fe6b](https://github.com/y3owk1n/neru/commit/da3fe6b0d5115b231f5f461eed7e5d26b5dc47c6))
* **eventtap:** prevent use-after-free by always dispatching cleanup asynchronously ([#556](https://github.com/y3owk1n/neru/issues/556)) ([277f4fa](https://github.com/y3owk1n/neru/commit/277f4fae2a6624d6ce0a6426a8a8bc57ccfdfe6b))
* **eventtap:** remove 150ms enable delay for instant key capture after mode activation ([#555](https://github.com/y3owk1n/neru/issues/555)) ([8c6d0df](https://github.com/y3owk1n/neru/commit/8c6d0df37b78f5dc6003ea530e1919434da466e6))
* **recursive-grid:** avoid center sub-key preview overlap ([#558](https://github.com/y3owk1n/neru/issues/558)) ([4daea67](https://github.com/y3owk1n/neru/commit/4daea67b1b7647379f6a71ce538b596de02d27d4))
* slim down default config and improve docs ([#552](https://github.com/y3owk1n/neru/issues/552)) ([3b48bc7](https://github.com/y3owk1n/neru/commit/3b48bc71afa9f0015d66766640fa58d87eadd98b))

## [1.25.0](https://github.com/y3owk1n/neru/compare/v1.24.0...v1.25.0) (2026-03-08)


### Features

* **action:** add --center flag to move_mouse command ([#516](https://github.com/y3owk1n/neru/issues/516)) ([d462bbe](https://github.com/y3owk1n/neru/commit/d462bbe58fd0843d556a244e1c417b572da48a0c))
* **hotkeys:** support function keys F13 through F20 ([#524](https://github.com/y3owk1n/neru/issues/524)) ([5ba6fc4](https://github.com/y3owk1n/neru/commit/5ba6fc4adbc4f64e285c333294bd870e138eeb9d))
* make `backspace` configurable in config for each mode ([#530](https://github.com/y3owk1n/neru/issues/530)) ([c989188](https://github.com/y3owk1n/neru/commit/c9891882b3b11e152d812b785188c4fe9de5d52c))
* **overlay:** implements auto detected `padding` and `border radius` labels ([#526](https://github.com/y3owk1n/neru/issues/526)) ([6f12b54](https://github.com/y3owk1n/neru/commit/6f12b547633018cd617823d7f85e635dfd93c70a))
* **recursive-grid:** add optional rounded label badge backgrounds with theme-aware styling ([#512](https://github.com/y3owk1n/neru/issues/512)) ([d74c3d1](https://github.com/y3owk1n/neru/commit/d74c3d1af5524c87872caefd35f420f7f087033b))


### Bug Fixes

* centralize key mapping with unified ValidNamedKeys registry ([#531](https://github.com/y3owk1n/neru/issues/531)) ([9127b7a](https://github.com/y3owk1n/neru/commit/9127b7a4076b6af6d7c6cd01c0e001fa0ce670e4))
* **config:** disable file logging by default ([#529](https://github.com/y3owk1n/neru/issues/529)) ([30bb9ee](https://github.com/y3owk1n/neru/commit/30bb9eef57e0d32ec8cc71671873b0cb743eafbb))
* **config:** move all visual related configuration to `ui` section ([#533](https://github.com/y3owk1n/neru/issues/533)) ([3947c75](https://github.com/y3owk1n/neru/commit/3947c75661cefa3f97ba21c73e1a4547e2125666))
* **config:** propagate service config updates during hot-reload ([#521](https://github.com/y3owk1n/neru/issues/521)) ([26d1d19](https://github.com/y3owk1n/neru/commit/26d1d19c02997b731dc28a579ef72d6e3a6eebae))
* **config:** rename corner_radius to border_radius for consistency ([#532](https://github.com/y3owk1n/neru/issues/532)) ([0e14253](https://github.com/y3owk1n/neru/commit/0e142530d4bb38328bbe02071e88aa54e6575f4d))
* **cursor:** add settling delay before cursor restore after click actions ([#514](https://github.com/y3owk1n/neru/issues/514)) ([da4de9d](https://github.com/y3owk1n/neru/commit/da4de9d9803f6fc020e88b1f3f3ad5d79540c5db))
* **docs:** `backspace` is not supported for `reset_key` for now ([#520](https://github.com/y3owk1n/neru/issues/520)) ([7e14d56](https://github.com/y3owk1n/neru/commit/7e14d56196a4b857a85365b565cef9725964312f))

## [1.24.0](https://github.com/y3owk1n/neru/compare/v1.23.0...v1.24.0) (2026-03-06)


### Features

* add theme-aware default for label_color - Closes [#489](https://github.com/y3owk1n/neru/issues/489) ([#491](https://github.com/y3owk1n/neru/issues/491)) ([9d22a6e](https://github.com/y3owk1n/neru/commit/9d22a6eeab11a52def9b29ec38525cd80531a091))
* **cursor:** Add `center_cursor_position` option ([#504](https://github.com/y3owk1n/neru/issues/504)) ([32f903a](https://github.com/y3owk1n/neru/commit/32f903ae24e46a3ccfe25246d0b78b1cea2349fa))
* implements program wide theme aware config for all colors ([#500](https://github.com/y3owk1n/neru/issues/500)) ([8201eb4](https://github.com/y3owk1n/neru/commit/8201eb49a32c1022bbfba160f4a4eb02d2aac383))
* stable reference keyboard layout with auto-detection and config override ([#507](https://github.com/y3owk1n/neru/issues/507)) ([c5cad50](https://github.com/y3owk1n/neru/commit/c5cad5048cd3d94047cc5a29bb18e2f56a3c3870))


### Bug Fixes

* **config:** revamp the default colors ([#505](https://github.com/y3owk1n/neru/issues/505)) ([c8b4d99](https://github.com/y3owk1n/neru/commit/c8b4d999674215fdc88af9c6234d37a138660051))
* eliminate duplicate configSnapshot() in app activation path ([#494](https://github.com/y3owk1n/neru/issues/494)) ([972181b](https://github.com/y3owk1n/neru/commit/972181b259d365939a5f67a581d4efcb7d716be7))
* **ipc:** wire IPC reload through app-level config reload and fix stale config ([#496](https://github.com/y3owk1n/neru/issues/496)) ([6ce064d](https://github.com/y3owk1n/neru/commit/6ce064d620a9c69f80657c74dd89b0ca4ddd0b2c))
* **lifecycle:** remove dead q.Style write, keep cache invalidation ([#495](https://github.com/y3owk1n/neru/issues/495)) ([315134a](https://github.com/y3owk1n/neru/commit/315134a83c2bb61f1f4bcb48fa70cab2afc981f5))
* prevent event tap from blocking native thread and fix deadlock in callback cleanup ([#509](https://github.com/y3owk1n/neru/issues/509)) ([9b98230](https://github.com/y3owk1n/neru/commit/9b982309ef72bf2363d5399c2591bda3eaeb0845))
* **recursive-grid:** execute action on final depth selection instead of when reaching max depth ([#502](https://github.com/y3owk1n/neru/issues/502)) ([920104d](https://github.com/y3owk1n/neru/commit/920104d85df7a1cac6f249642b90ec9667631024))

## [1.23.0](https://github.com/y3owk1n/neru/compare/v1.22.1...v1.23.0) (2026-03-04)


### Features

* add auto_exit_actions config option for modes ([#486](https://github.com/y3owk1n/neru/issues/486)) ([e70f6aa](https://github.com/y3owk1n/neru/commit/e70f6aa35bc8f84fdcb225b46bf0017f6dafceef))

## [1.22.1](https://github.com/y3owk1n/neru/compare/v1.22.0...v1.22.1) (2026-03-03)


### Bug Fixes

* default reset_key to space in grid and recursive-grid modes ([#481](https://github.com/y3owk1n/neru/issues/481)) ([b39c6a9](https://github.com/y3owk1n/neru/commit/b39c6a98d865b425c05e4a0ce5ef75809ebe3554))
* **docs:** need `--action` for command with action ([0789121](https://github.com/y3owk1n/neru/commit/07891213752d8e10cefd7c9a982f1c1e1106b102))

## [1.22.0](https://github.com/y3owk1n/neru/compare/v1.21.4...v1.22.0) (2026-03-01)


### Features

* remove profile and metrics features ([#474](https://github.com/y3owk1n/neru/issues/474)) ([f53f3ef](https://github.com/y3owk1n/neru/commit/f53f3ef6c9325e9c45490bd31c2faccb5f789a08))


### Bug Fixes

* also support `-c` and `--config` for launch command ([#476](https://github.com/y3owk1n/neru/issues/476)) ([f1b890d](https://github.com/y3owk1n/neru/commit/f1b890d1a47e4b8a502919cbda32d8542c756e9e))

## [1.21.4](https://github.com/y3owk1n/neru/compare/v1.21.3...v1.21.4) (2026-02-28)


### Bug Fixes

* add mutex to protect indicatorConfig from concurrent access ([#469](https://github.com/y3owk1n/neru/issues/469)) ([79aecb8](https://github.com/y3owk1n/neru/commit/79aecb82ed419cf030b3694f18f4570676338a8d))
* **bridge:** add mutex to protect global appWatcher from data races ([#465](https://github.com/y3owk1n/neru/issues/465)) ([7db27b8](https://github.com/y3owk1n/neru/commit/7db27b86fc84b9e3e47a34677fcfa12320fdd69d))
* **bridge:** add mutex to protect global logger from data races ([#464](https://github.com/y3owk1n/neru/issues/464)) ([ec6cf07](https://github.com/y3owk1n/neru/commit/ec6cf073cdc7760356072c15649b324c1b2f11fb))
* **bridge:** cancel pending enable block in disableEventTap ([#451](https://github.com/y3owk1n/neru/issues/451)) ([38f399a](https://github.com/y3owk1n/neru/commit/38f399a029390406af4b81aaa2b06f2030b9c58e))
* **config:** change default font_size to `10.0` ([#449](https://github.com/y3owk1n/neru/issues/449)) ([d387caa](https://github.com/y3owk1n/neru/commit/d387caa1049ae722cb7dde159d70bbf155bfb925))
* **config:** close Watch channel on context cancellation ([#470](https://github.com/y3owk1n/neru/issues/470)) ([6996684](https://github.com/y3owk1n/neru/commit/699668407d688bdb98f1b410265cfe0d58644ef8))
* **hints:** preserve mode state during refresh and enable auto-activation ([#454](https://github.com/y3owk1n/neru/issues/454)) ([7a1accc](https://github.com/y3owk1n/neru/commit/7a1accca4d5ca40b70b08caa1689e6a5b8f2f16e))
* **infra:** add mutex synchronization for eventtap adapter state transitions ([#471](https://github.com/y3owk1n/neru/issues/471)) ([56b2045](https://github.com/y3owk1n/neru/commit/56b20458a182703b79521a08e66be4c2eb4be4d1))
* **lifecycle:** resolve TOCTOU race in handleScreenParametersChange ([#466](https://github.com/y3owk1n/neru/issues/466)) ([bbc0ba6](https://github.com/y3owk1n/neru/commit/bbc0ba68aff959e20a0d2ac2c3938976c84c0c9b))
* **logger:** resolve data race in global logger access ([#463](https://github.com/y3owk1n/neru/issues/463)) ([f6c4d0c](https://github.com/y3owk1n/neru/commit/f6c4d0c248d7a166273a41938a5339c87b1c886d))
* **overlayutil:** validate generation to prevent stale callback race ([#467](https://github.com/y3owk1n/neru/issues/467)) ([9788b42](https://github.com/y3owk1n/neru/commit/9788b42defe10a20b0ebd1e83fad2a65b213b6ef))
* **recursivegrid:** add screen-change handling with callback-based resize and TOCTOU guards ([#468](https://github.com/y3owk1n/neru/issues/468)) ([a6fc091](https://github.com/y3owk1n/neru/commit/a6fc0915901653b09dfb8e3f35071452b7ef4d13))
* **scroll:** add mutex synchronization for context state access ([#472](https://github.com/y3owk1n/neru/issues/472)) ([c10bcfe](https://github.com/y3owk1n/neru/commit/c10bcfe9da8ca63c218e82806aa3b917179791e2))

## [1.21.3](https://github.com/y3owk1n/neru/compare/v1.21.2...v1.21.3) (2026-02-25)


### Bug Fixes

* **accessibility:** add pointer fast-path in Element.Equal to avoid CGo on cache hits ([#438](https://github.com/y3owk1n/neru/issues/438)) ([1a2a3f8](https://github.com/y3owk1n/neru/commit/1a2a3f8ded8b06a684353ebe7f97adbb3fa2137e))
* **accessibility:** use nil instead of empty slice for leaf node children ([#437](https://github.com/y3owk1n/neru/issues/437)) ([a422f9a](https://github.com/y3owk1n/neru/commit/a422f9ae12e892dd8f85f2c1f854257bf15851e2))
* **bridge:** avoid temporary NSString allocation in prefix matching loops ([#435](https://github.com/y3owk1n/neru/issues/435)) ([32451f4](https://github.com/y3owk1n/neru/commit/32451f45ffac80bac6ef219e80ac543e4a50005a))
* **bridge:** use NSSet for O(1) lookup in NeruDrawIncrementGrid removal pass ([#436](https://github.com/y3owk1n/neru/issues/436)) ([5fb5551](https://github.com/y3owk1n/neru/commit/5fb555112d5900394a1539a09d5d81601b5a8df2))
* **eventtap:** replace dispatch_sync with os_unfair_lock for hotkey lookup ([#433](https://github.com/y3owk1n/neru/issues/433)) ([029b767](https://github.com/y3owk1n/neru/commit/029b76714403bacc45f7d86b282a3dada7465560))
* **gc:** replace runtime.ReadMemStats with runtime/metrics to avoid STW pause ([#439](https://github.com/y3owk1n/neru/issues/439)) ([3c97f48](https://github.com/y3owk1n/neru/commit/3c97f48c134b6cb3e7fff45f90ef0e837a802b69))
* **grid:** gate runtime.ReadMemStats behind debug log level in DrawGrid ([#441](https://github.com/y3owk1n/neru/issues/441)) ([d94227f](https://github.com/y3owk1n/neru/commit/d94227f3575cceeefbaba1fc5aaf5f40be5f328f))
* **grid:** reuse Grid.Index() in drawGridIncrementalStructural instead of rebuilding maps ([#445](https://github.com/y3owk1n/neru/issues/445)) ([0ea1493](https://github.com/y3owk1n/neru/commit/0ea1493de0c4abaa611a758d27ac8c470214afb8))
* **hints:** avoid map allocation in hintsAreStructurallyEqual on hot path ([#442](https://github.com/y3owk1n/neru/issues/442)) ([2b239bf](https://github.com/y3owk1n/neru/commit/2b239bf94f5e1b379b34b20e81714f13f3add54f))
* **hints:** remove element caching from HintService ([#444](https://github.com/y3owk1n/neru/issues/444)) ([cb45be1](https://github.com/y3owk1n/neru/commit/cb45be12e322f8c9bdf2d30df8b34cb9a51bf036))
* **hints:** replace fmt.Sprintf map keys with image.Point in drawHintsIncrementalStructural ([#443](https://github.com/y3owk1n/neru/issues/443)) ([b495951](https://github.com/y3owk1n/neru/commit/b49595117ca260d7b0438d69cd390fda135af37c))
* **overlays:** cache hint labels and add drawMu to prevent use-after-free across all overlays ([#434](https://github.com/y3owk1n/neru/issues/434)) ([30243d9](https://github.com/y3owk1n/neru/commit/30243d9db314bc32cbebc64a355dd6b2adaa68ca))
* **overlay:** use dirty-rect partial redraw for match-prefix-only updates ([#431](https://github.com/y3owk1n/neru/issues/431)) ([2ca0373](https://github.com/y3owk1n/neru/commit/2ca03739cb2289ee2479b23123bb3ea95a953e86))
* **overlay:** use system font as default, cache NSFont, and improve font resolution ([#446](https://github.com/y3owk1n/neru/issues/446)) ([5f5c08a](https://github.com/y3owk1n/neru/commit/5f5c08a0c9a1579e7a07d2685c2bfb6b8890a6ab))
* **tree:** add sync.Pool for TreeNode to reduce GC pressure ([#440](https://github.com/y3owk1n/neru/issues/440)) ([b4e9290](https://github.com/y3owk1n/neru/commit/b4e9290e82d5e8ff45ac4a7bb3d4b318478f3912))

## [1.21.2](https://github.com/y3owk1n/neru/compare/v1.21.1...v1.21.2) (2026-02-24)


### Bug Fixes

* **accessibility:** use priority queue for per-role TTL eviction in InfoCache ([#422](https://github.com/y3owk1n/neru/issues/422)) ([420ea16](https://github.com/y3owk1n/neru/commit/420ea16ac69dc6e75e6edda5bd894e1f17b68b56))
* **eventtap:** use O(1) lookup table for hotkey matching ([#425](https://github.com/y3owk1n/neru/issues/425)) ([77c80fa](https://github.com/y3owk1n/neru/commit/77c80fad34cdbe5d9a91b8fb689b1bead1a840f8))
* **hints:** add max_depth config for accessibility tree traversal safety ([#420](https://github.com/y3owk1n/neru/issues/420)) ([4d40358](https://github.com/y3owk1n/neru/commit/4d40358b6a8810383669933996c1595cbe613e7b))
* **hints:** make parallel tree-building threshold configurable and lower default to 20 ([#427](https://github.com/y3owk1n/neru/issues/427)) ([112e6fd](https://github.com/y3owk1n/neru/commit/112e6fd755e6e65130e6cb24a66013937599eff7))
* **overlay:** cache parsed hex colors to eliminate redundant parsing ([#426](https://github.com/y3owk1n/neru/issues/426)) ([82de189](https://github.com/y3owk1n/neru/commit/82de1899aa1ac42f8874ccf1cf2da0ddc4cf3a34))
* **overlay:** replace NSDictionary with typed model classes for hint and grid cell data ([#423](https://github.com/y3owk1n/neru/issues/423)) ([3d5158e](https://github.com/y3owk1n/neru/commit/3d5158e20441cbe705bad9aa42be49b24edf89fa))
* replace per-node debug logs with aggregate statistics ([#429](https://github.com/y3owk1n/neru/issues/429)) ([34ead23](https://github.com/y3owk1n/neru/commit/34ead23785561f2f776198bcdcbdeb0703138e26))

## [1.21.1](https://github.com/y3owk1n/neru/compare/v1.21.0...v1.21.1) (2026-02-23)


### Bug Fixes

* **accessibility:** prevent AXUIElementRef leaks by releasing tree nodes after use ([#418](https://github.com/y3owk1n/neru/issues/418)) ([fd80ec3](https://github.com/y3owk1n/neru/commit/fd80ec3768fbe0ff4dfa01edaad0a0a06cd0e2f4))
* **bridge:** add explicit __strong qualifiers to ObjC fields in EventTapContext struct ([#417](https://github.com/y3owk1n/neru/issues/417)) ([1809167](https://github.com/y3owk1n/neru/commit/18091675c61a6ddafda85961162843575f72c7a7))
* **bridge:** enable ARC and fix memory management in bridge package ([#416](https://github.com/y3owk1n/neru/issues/416)) ([00ce086](https://github.com/y3owk1n/neru/commit/00ce086688385fc23ad248f16ed4b398241e2f58))
* **overlay:** include size in hint dicts and use position as center directly ([#415](https://github.com/y3owk1n/neru/issues/415)) ([a931c5a](https://github.com/y3owk1n/neru/commit/a931c5a673142474cffb53207e6c20e1fdf6be98))
* **overlay:** switch to layer-backed rendering with Retina/multi-monitor support ([#412](https://github.com/y3owk1n/neru/issues/412)) ([77e2be5](https://github.com/y3owk1n/neru/commit/77e2be5b4c1792ac6c925b121044ca612d04c6b1))
* **overlay:** use NSPanel with non-activating style to prevent focus stealing ([#414](https://github.com/y3owk1n/neru/issues/414)) ([d04a0c4](https://github.com/y3owk1n/neru/commit/d04a0c4ebd118dcc87a31cb69abf300e3b39473b))

## [1.21.0](https://github.com/y3owk1n/neru/compare/v1.20.0...v1.21.0) (2026-02-22)


### Features

* add configurable mode indicator overlay for every mode ([#408](https://github.com/y3owk1n/neru/issues/408)) ([3463c7e](https://github.com/y3owk1n/neru/commit/3463c7e373d22235ace5325255887bb96e19d84d))


### Bug Fixes

* standardize overlay creation and lifecycle across components ([#410](https://github.com/y3owk1n/neru/issues/410)) ([35285c9](https://github.com/y3owk1n/neru/commit/35285c94145d3c5215332799ec0d019eca1a610b))

## [1.20.0](https://github.com/y3owk1n/neru/compare/v1.19.0...v1.20.0) (2026-02-20)


### Features

* **recursive_grid:** allow `grid_cols` and `grid_rows` instead of a fixed NxN ([#404](https://github.com/y3owk1n/neru/issues/404)) ([84c445e](https://github.com/y3owk1n/neru/commit/84c445e744243df743e046045da241d968f1cdbf))
* **recursive_grid:** split `min_size` to `min_size_width` and `min_size_height` ([#405](https://github.com/y3owk1n/neru/issues/405)) ([50ce224](https://github.com/y3owk1n/neru/commit/50ce2243409b67f783ea98493a5e87bc66b8e0a0))
* rename `quadgrid` to `recursive_grid` ([#403](https://github.com/y3owk1n/neru/issues/403)) ([1c251bb](https://github.com/y3owk1n/neru/commit/1c251bb68801cd1f94f85c2902611d761e555154))
* **systray:** add version-aware docs URL with fallback to main ([#400](https://github.com/y3owk1n/neru/issues/400)) ([28f3c9b](https://github.com/y3owk1n/neru/commit/28f3c9b3b33e76aebb4f846bc8b620cecfd16e86))
* use hex alpha for transparency control ([#399](https://github.com/y3owk1n/neru/issues/399)) ([50f4056](https://github.com/y3owk1n/neru/commit/50f405608d25b77fa7fc30aaab78e634ae56def3))


### Bug Fixes

* replace NSWindowSharingReadWrite with NSWindowSharingReadOnly ([#396](https://github.com/y3owk1n/neru/issues/396)) ([f0774b0](https://github.com/y3owk1n/neru/commit/f0774b0e4669b0676d85c703bf678c50856c92cd))

## [1.19.0](https://github.com/y3owk1n/neru/compare/v1.18.3...v1.19.0) (2026-02-19)


### Features

* add screen share overlay hiding via config, CLI, and system tray ([#390](https://github.com/y3owk1n/neru/issues/390)) ([dad9b7a](https://github.com/y3owk1n/neru/commit/dad9b7a0e666ba89fa1d3c3cc01837480dc84297))
* **hints:** add opt-in Mission Control detection with hybrid caching ([#387](https://github.com/y3owk1n/neru/issues/387)) ([b215c83](https://github.com/y3owk1n/neru/commit/b215c837e574b64300568948a03aed25a18c6472))
* **quadgrid:** add configurable grid size support ([#393](https://github.com/y3owk1n/neru/issues/393)) ([cb4479b](https://github.com/y3owk1n/neru/commit/cb4479ba342b20c7eee1e76f1c0f0c55f178f55e))

## [1.18.3](https://github.com/y3owk1n/neru/compare/v1.18.2...v1.18.3) (2026-02-16)


### Bug Fixes

* **config:** normalize fullwidth CJK characters in key comparison ([#385](https://github.com/y3owk1n/neru/issues/385)) ([123b6fd](https://github.com/y3owk1n/neru/commit/123b6fd6b659099cb0cac6b2b0a8c2802b0fc952))
* **keymap:** fix thread safety issues — use-after-free, MRC memory leaks, and TIS main-thread requirement ([#384](https://github.com/y3owk1n/neru/issues/384)) ([515b0af](https://github.com/y3owk1n/neru/commit/515b0af6c63d7e783e5608755be41b92a83db4aa))
* remove unused `flake.lock` ([57363f6](https://github.com/y3owk1n/neru/commit/57363f6cd363c2dc3deb0868217f3e49e538df39))

## [1.18.2](https://github.com/y3owk1n/neru/compare/v1.18.1...v1.18.2) (2026-02-15)


### Bug Fixes

* **eventtap:** include Shift modifier in key callback and normalize special key strings ([#379](https://github.com/y3owk1n/neru/issues/379)) ([4c7a2b3](https://github.com/y3owk1n/neru/commit/4c7a2b3708815e4d292b24a529188dbe13938d1c))
* **keymap:** debounce keyboard layout change notifications ([#378](https://github.com/y3owk1n/neru/issues/378)) ([b66c425](https://github.com/y3owk1n/neru/commit/b66c42551181584aef2c85f87f017863cc01dc71))
* **keymap:** derive kKeyCodeMaxPrintable from enum for robustness ([#381](https://github.com/y3owk1n/neru/issues/381)) ([b11a459](https://github.com/y3owk1n/neru/commit/b11a45932b4f0910eaddce4b1b9a1140c693ce4c))
* **keymap:** generic keyboard layout support ([#376](https://github.com/y3owk1n/neru/issues/376)) ([81be0db](https://github.com/y3owk1n/neru/commit/81be0db582adc9c50375b9ba60b8004484362dee))
* **keymap:** pre-cache Shift+Caps modifier combination ([#380](https://github.com/y3owk1n/neru/issues/380)) ([965c29c](https://github.com/y3owk1n/neru/commit/965c29c842bcb8a77aae3ee7a13ff2cc0d6c6be3))

## [1.18.1](https://github.com/y3owk1n/neru/compare/v1.18.0...v1.18.1) (2026-02-10)


### Bug Fixes

* **hint_service:** optimize cache access with RWMutex and batch cleanup ([#371](https://github.com/y3owk1n/neru/issues/371)) ([d8f3e18](https://github.com/y3owk1n/neru/commit/d8f3e182fdbd44b276f9809401549b8613565a0c))
* **overlayutil:** release callback ID on timeout and cancel paths ([#370](https://github.com/y3owk1n/neru/issues/370)) ([314e78b](https://github.com/y3owk1n/neru/commit/314e78b872d43c540d1316f45e1bffc298918a45))
* **state:** add unsubscribe support to enabled state callbacks ([#373](https://github.com/y3owk1n/neru/issues/373)) ([6ccb54f](https://github.com/y3owk1n/neru/commit/6ccb54fef081896280bfae733f466ffd2871e2fb))
* **systray:** ensure NSApplication runs on main thread to prevent SIGTRAP ([#375](https://github.com/y3owk1n/neru/issues/375)) ([619848a](https://github.com/y3owk1n/neru/commit/619848a0617ef0ac409aaf5d27b1028da88401dc))
* **systray:** properly link to `bug report` and `feature request` on github ([#367](https://github.com/y3owk1n/neru/issues/367)) ([2a1bb38](https://github.com/y3owk1n/neru/commit/2a1bb38656b14b925017decc729f1ce1d8eec85a))

## [1.18.0](https://github.com/y3owk1n/neru/compare/v1.17.1...v1.18.0) (2026-02-07)


### Features

* **systray:** add ability to toggle visibility of systray via config ([#365](https://github.com/y3owk1n/neru/issues/365)) ([de0fcd0](https://github.com/y3owk1n/neru/commit/de0fcd0cc2f2f6230cbf212f807a3157ae3ea47d))
* **systray:** add submenu separator and more help links ([#361](https://github.com/y3owk1n/neru/issues/361)) ([117e86a](https://github.com/y3owk1n/neru/commit/117e86af6ba566707388a5775b1d3eaa40b2fe30))
* **systray:** remove `systray` dependency with own implementation ([#357](https://github.com/y3owk1n/neru/issues/357)) ([27a21ed](https://github.com/y3owk1n/neru/commit/27a21edb392843c18bd8e2b244fa04b3890dd36f))
* **systray:** restructure menu items and add notification for copy version ([#359](https://github.com/y3owk1n/neru/issues/359)) ([1ccdf8b](https://github.com/y3owk1n/neru/commit/1ccdf8bbe98223c7c33d9c78ed1643e658f98e2b))


### Bug Fixes

* **systray:** remove unnecessary tooltips, annoying ([#363](https://github.com/y3owk1n/neru/issues/363)) ([81ba09a](https://github.com/y3owk1n/neru/commit/81ba09a9b526df81c40797ee727e4d73304e0aeb))

## [1.17.1](https://github.com/y3owk1n/neru/compare/v1.17.0...v1.17.1) (2026-02-02)


### Bug Fixes

* **overlay:** ensure grid borders are visible at screen edges ([#355](https://github.com/y3owk1n/neru/issues/355)) ([a0fdd77](https://github.com/y3owk1n/neru/commit/a0fdd77456ba4cc4847351537a7e02436b6073da))
* **quadgrid:** nicer quadgrid default border ([#356](https://github.com/y3owk1n/neru/issues/356)) ([45030c0](https://github.com/y3owk1n/neru/commit/45030c0b0ba5e1075de68a21a12d86a94ed5d809))
* **ui:** offset odd border widths for nicer grid rendering ([#353](https://github.com/y3owk1n/neru/issues/353)) ([01cddd0](https://github.com/y3owk1n/neru/commit/01cddd0e03c5f9f7d0eac1c90e00f97a336470ef))

## [1.17.0](https://github.com/y3owk1n/neru/compare/v1.16.0...v1.17.0) (2026-02-02)


### Features

* **mode:** add quad-grid mode ([#352](https://github.com/y3owk1n/neru/issues/352)) ([ac40b60](https://github.com/y3owk1n/neru/commit/ac40b60aac29d0e3e04e1b49b51af0f86406b2de))


### Bug Fixes

* bypass input method by mapping key code directly ([#346](https://github.com/y3owk1n/neru/issues/346)) ([11bc421](https://github.com/y3owk1n/neru/commit/11bc421a20babda5b00df01015f0edb127f74d23))
* **eventtap:** resolve race conditions in lifecycle management ([#348](https://github.com/y3owk1n/neru/issues/348)) ([518ca19](https://github.com/y3owk1n/neru/commit/518ca196399f3385f9d7f3bc71339cef744c7ff9))

## [1.16.0](https://github.com/y3owk1n/neru/compare/v1.15.1...v1.16.0) (2026-01-31)


### Features

* **scroll:** remove legacy scroll area and replace with label ([#337](https://github.com/y3owk1n/neru/issues/337)) ([34b51fd](https://github.com/y3owk1n/neru/commit/34b51fd2677155c46b11a0b79090952026e6f474))


### Bug Fixes

* **bridge:** ensure overlays persist across macOS spaces ([#340](https://github.com/y3owk1n/neru/issues/340)) ([34d1933](https://github.com/y3owk1n/neru/commit/34d193317e1b8110ae0013518a30cd7d11803161))
* **bridge:** resolve overlay issue on spaces and full screen ([#342](https://github.com/y3owk1n/neru/issues/342)) ([3d347d5](https://github.com/y3owk1n/neru/commit/3d347d521ec3371178c96f173a968c0ec30463c0))
* **lifecycle:** only resize overlays when need to ([b78317e](https://github.com/y3owk1n/neru/commit/b78317e10546da55af57deeb901d58c44c9ef3be))

## [1.15.1](https://github.com/y3owk1n/neru/compare/v1.15.0...v1.15.1) (2026-01-26)


### Bug Fixes

* add support for customisable exit and reset key ([#334](https://github.com/y3owk1n/neru/issues/334)) ([b945da6](https://github.com/y3owk1n/neru/commit/b945da68e156e5d397f507ec8981a5c139960521))

## [1.15.0](https://github.com/y3owk1n/neru/compare/v1.14.1...v1.15.0) (2026-01-24)


### Features

* **accessibility:** add support for macos stage manager for hints ([#330](https://github.com/y3owk1n/neru/issues/330)) ([bed96d8](https://github.com/y3owk1n/neru/commit/bed96d88bb6711b9168100b1ae359b9c5502878f))
* add configurable mouse action refresh delay for hints mode ([#324](https://github.com/y3owk1n/neru/issues/324)) ([cffc408](https://github.com/y3owk1n/neru/commit/cffc408dd1d41014088747dcc17ce929343a8157))
* add mouse movement via keyboard and CLI commands ([#309](https://github.com/y3owk1n/neru/issues/309)) ([0b09be6](https://github.com/y3owk1n/neru/commit/0b09be6f5c90ed05d0e5c879ebd5ed34761bc649))


### Bug Fixes

* **accessibility:** resolve menubar instability and race conditions ([#328](https://github.com/y3owk1n/neru/issues/328)) ([1cbe1c3](https://github.com/y3owk1n/neru/commit/1cbe1c3454b46391f7ac85f8f4a81f4f6ab404c7))
* **hints:** prevent stale hints from displaying during label refresh ([#326](https://github.com/y3owk1n/neru/issues/326)) ([8ea4154](https://github.com/y3owk1n/neru/commit/8ea4154aa18437e24e4e194e35aa498b7af7a570))

## [1.14.1](https://github.com/y3owk1n/neru/compare/v1.14.0...v1.14.1) (2026-01-18)


### Bug Fixes

* **action:** improve mouse_down/mouse_up reliability for native macOS apps ([#299](https://github.com/y3owk1n/neru/issues/299)) ([a60bd2d](https://github.com/y3owk1n/neru/commit/a60bd2dde97e31d3b713f94a6d0f4e0abaedff7c))
* improve plist with nix ([#305](https://github.com/y3owk1n/neru/issues/305)) ([84d1aeb](https://github.com/y3owk1n/neru/commit/84d1aebbb71f8a395fa356c2159fd38964b1797d))

## [1.14.0](https://github.com/y3owk1n/neru/compare/v1.13.0...v1.14.0) (2026-01-08)


### Features

* simplify action mode with direct action keybindings in hints/grid mode ([#295](https://github.com/y3owk1n/neru/issues/295)) ([7531361](https://github.com/y3owk1n/neru/commit/75313612eea6085b75240dee783047b81af2fd25))

## [1.13.0](https://github.com/y3owk1n/neru/compare/v1.12.3...v1.13.0) (2026-01-08)


### Features

* implements configurable scroll keybindings ([#291](https://github.com/y3owk1n/neru/issues/291)) ([250c412](https://github.com/y3owk1n/neru/commit/250c4121bef340ee186a7b5b2d36494cf11c305b))

## [1.12.3](https://github.com/y3owk1n/neru/compare/v1.12.2...v1.12.3) (2025-12-26)


### Bug Fixes

* do not use `devbox` to build, set the environment manually ([#281](https://github.com/y3owk1n/neru/issues/281)) ([75ec201](https://github.com/y3owk1n/neru/commit/75ec201b56f6259558825a46ff13ce37e5c623eb))

## [1.12.2](https://github.com/y3owk1n/neru/compare/v1.12.1...v1.12.2) (2025-12-21)


### Bug Fixes

* detect secure input and abort ([#277](https://github.com/y3owk1n/neru/issues/277)) ([a3d78c4](https://github.com/y3owk1n/neru/commit/a3d78c47cc6019f50d8d9aa98223d2c4cb79b3c0))

## [1.12.1](https://github.com/y3owk1n/neru/compare/v1.12.0...v1.12.1) (2025-12-12)


### Bug Fixes

* **accessibility:** adjust mouse click event timing to prevent in-transit clicks ([#272](https://github.com/y3owk1n/neru/issues/272)) ([2889bef](https://github.com/y3owk1n/neru/commit/2889befa82f352249549cb1ccc01e98cbb73420f))
* add grid character validation and custom labels support ([#269](https://github.com/y3owk1n/neru/issues/269)) ([0a16068](https://github.com/y3owk1n/neru/commit/0a16068c6e292d78ee6109cf71c0804da0861353))
* **grid:** fix prefixes not initialized in cached grids ([#271](https://github.com/y3owk1n/neru/issues/271)) ([01f92f4](https://github.com/y3owk1n/neru/commit/01f92f438e120e0a2a6dad5d025be5a7476dd0f1))
* prevent empty grid state when typing invalid key sequences ([#270](https://github.com/y3owk1n/neru/issues/270)) ([b2dd915](https://github.com/y3owk1n/neru/commit/b2dd915a0f2642fa5afee1900240e38257b91a69))
* support numbers and symbols in grid and hints character configurations ([#267](https://github.com/y3owk1n/neru/issues/267)) ([6fe4513](https://github.com/y3owk1n/neru/commit/6fe4513cb784984528480c47851e64e60fcd1a6a))

## [1.12.0](https://github.com/y3owk1n/neru/compare/v1.11.1...v1.12.0) (2025-12-02)


### Features

* add devbox development environment support  ([#261](https://github.com/y3owk1n/neru/issues/261)) ([7551025](https://github.com/y3owk1n/neru/commit/7551025884d9907f0d10ad22a911648a963eebfc))
* **cli:** implement services CLI for launchd management ([#258](https://github.com/y3owk1n/neru/issues/258)) ([f6e014a](https://github.com/y3owk1n/neru/commit/f6e014a96ae1bf6b1aff764100d1c02a6b2b5f1e))
* **nix:** add launchd configuration options to home-manager module ([#256](https://github.com/y3owk1n/neru/issues/256)) ([8e2e1c7](https://github.com/y3owk1n/neru/commit/8e2e1c711e99d8029e9fac6d125f516baad6e129))
* **overlay:** implement native macOS overlay windows for grid and hints rendering ([#253](https://github.com/y3owk1n/neru/issues/253)) ([52eebb1](https://github.com/y3owk1n/neru/commit/52eebb16951db20785b3ef615aa01e278b753bef))


### Performance Improvements

* comprehensive performance optimizations for hint generation, caching and accelsibility processing ([#259](https://github.com/y3owk1n/neru/issues/259)) ([ac62d79](https://github.com/y3owk1n/neru/commit/ac62d79dcd37f6facd5e6282cd7a6128e98e23e9))

## [1.11.1](https://github.com/y3owk1n/neru/compare/v1.11.0...v1.11.1) (2025-11-30)


### Bug Fixes

* improve unsafe pointer handling for C callback interop ([#250](https://github.com/y3owk1n/neru/issues/250)) ([50c0929](https://github.com/y3owk1n/neru/commit/50c092934851bfbd568eb933720d37e19601da1c))

## [1.11.0](https://github.com/y3owk1n/neru/compare/v1.10.5...v1.11.0) (2025-11-30)


### Features

* **modes:** add Action and Scroll navigation modes with Mode interface ([#238](https://github.com/y3owk1n/neru/issues/238)) ([8c55ec4](https://github.com/y3owk1n/neru/commit/8c55ec44bf85cb84ee84f4523cfc117af169e168))
* **test:** enhance integration tests with comprehensive coverage ([#242](https://github.com/y3owk1n/neru/issues/242)) ([f44b1ea](https://github.com/y3owk1n/neru/commit/f44b1ea63105a4aa21d2a53eeaae7857d4261060))


### Bug Fixes

* resolve CLI nil pointer regression and add comprehensive tests ([#244](https://github.com/y3owk1n/neru/issues/244)) ([9a611d6](https://github.com/y3owk1n/neru/commit/9a611d6e6952b1b35d355871ffe1f0a33c5c8f4a))


### Performance Improvements

* implement accessibility query optimization ([#245](https://github.com/y3owk1n/neru/issues/245)) ([9ab4930](https://github.com/y3owk1n/neru/commit/9ab493040ade44750b0bd3ffca7d88546709cc68))
* implement grid rendering optimizations ([#247](https://github.com/y3owk1n/neru/issues/247)) ([dda783f](https://github.com/y3owk1n/neru/commit/dda783fdf027ad693c41a7a831a41ca56c4d42f4))
* implement hint filtering performance optimizations ([#246](https://github.com/y3owk1n/neru/issues/246)) ([8076df5](https://github.com/y3owk1n/neru/commit/8076df539597fbf68bb2e543df16300a9c7960fe))
* implement memory management optimizations ([#248](https://github.com/y3owk1n/neru/issues/248)) ([f54dedc](https://github.com/y3owk1n/neru/commit/f54dedcdf8074ab82a8df623ab1df37daab92737))

## [1.10.5](https://github.com/y3owk1n/neru/compare/v1.10.4...v1.10.5) (2025-11-28)


### Bug Fixes

* **config:** fix app-specific hints configuration and add tests ([#223](https://github.com/y3owk1n/neru/issues/223)) ([1ca2c38](https://github.com/y3owk1n/neru/commit/1ca2c38ad9941885dd6556994c38bffafc37a346))
* **overlay:** clear overlay when switching from scroll to hints/grid mode ([#228](https://github.com/y3owk1n/neru/issues/228)) ([20a23ea](https://github.com/y3owk1n/neru/commit/20a23eae7e560c97bf51ecebcbde284952c30092))
* **scroll:** improve responsiveness of scroll mode activation ([#225](https://github.com/y3owk1n/neru/issues/225)) ([7377a74](https://github.com/y3owk1n/neru/commit/7377a74e3c378aa0f21745c3aa146a4e9f9dbf06))


### Performance Improvements

* optimize memory and CPU usage ([#226](https://github.com/y3owk1n/neru/issues/226)) ([0b4560a](https://github.com/y3owk1n/neru/commit/0b4560a372d1604a3adc79245d08336c8cf80a5e))

## [1.10.4](https://github.com/y3owk1n/neru/compare/v1.10.3...v1.10.4) (2025-11-27)


### Bug Fixes

* cleanup for some unused code and functions ([#211](https://github.com/y3owk1n/neru/issues/211)) ([3093084](https://github.com/y3owk1n/neru/commit/30930844548d18093be9d6918ccd1704c4000fe8))
* **grid:** ensure grid overlay style updated in `reload config` ([#208](https://github.com/y3owk1n/neru/issues/208)) ([c08cb2a](https://github.com/y3owk1n/neru/commit/c08cb2a3e66442daee2240f34a0d5f2517f10c3e))
* **hints:** ensure hints using the configured config styles than just defaults ([#209](https://github.com/y3owk1n/neru/issues/209)) ([f7e808c](https://github.com/y3owk1n/neru/commit/f7e808c2a9d0b0ec6e6f714c370cee817740b5e5))
* **logger:** add consoleWriter parameter to Init for output control ([#215](https://github.com/y3owk1n/neru/issues/215)) ([6fbf809](https://github.com/y3owk1n/neru/commit/6fbf8092547c0561306d44cb2ea4f7a9caf8c0f7))
* minor refactoring to ensure functions are not too long ([#212](https://github.com/y3owk1n/neru/issues/212)) ([99ccfbf](https://github.com/y3owk1n/neru/commit/99ccfbfdc1c9195fee522307cfacbd5aac76cfad))


### Performance Improvements

* **overlay:** optimize memory usage in drawing operations ([#206](https://github.com/y3owk1n/neru/issues/206)) ([aac6119](https://github.com/y3owk1n/neru/commit/aac611944eef3347e7f15327d2a86f11451bedde))

## [1.10.3](https://github.com/y3owk1n/neru/compare/v1.10.2...v1.10.3) (2025-11-26)


### Bug Fixes

* add coding standard with stricter golangci config ([#196](https://github.com/y3owk1n/neru/issues/196)) ([8ab3f3b](https://github.com/y3owk1n/neru/commit/8ab3f3bc4577c3ec026d9aa9852abf794195de6c))
* add more test and update some existing tests ([#192](https://github.com/y3owk1n/neru/issues/192)) ([50a59af](https://github.com/y3owk1n/neru/commit/50a59afa0b42e4e62959ef80a0efdfa9ba28a61f))
* clang indent tab and format ([#202](https://github.com/y3owk1n/neru/issues/202)) ([8536bef](https://github.com/y3owk1n/neru/commit/8536bef1c4c869af7282898a956137317ac58a60))
* cleanup some obvious comments and add some comments within complex functions ([#203](https://github.com/y3owk1n/neru/issues/203)) ([58f5164](https://github.com/y3owk1n/neru/commit/58f5164535b0e12a82e83ef68af0a59676282c6f))
* crash in grid bench and move all bench test to its own file ([#191](https://github.com/y3owk1n/neru/issues/191)) ([97263a3](https://github.com/y3owk1n/neru/commit/97263a3ccc497991289ebd8e5ce89980d21be542))
* ensure tests are all with blackbox approach ([#189](https://github.com/y3owk1n/neru/issues/189)) ([33c2223](https://github.com/y3owk1n/neru/commit/33c2223210e9b3a5a4af2e09faf6e1a9f2723f15))
* make most struc private and expose getter and setter ([#197](https://github.com/y3owk1n/neru/issues/197)) ([83bdde4](https://github.com/y3owk1n/neru/commit/83bdde43cabee11a39d50e7075c160498b6a2266))
* no magic numbers and some refactoring to adhere coding style ([#200](https://github.com/y3owk1n/neru/issues/200)) ([04433ec](https://github.com/y3owk1n/neru/commit/04433ec5df62d1f90e6b404e5c87863cc089c1ab))
* remove `Get` keywords from getter ([#198](https://github.com/y3owk1n/neru/issues/198)) ([342b0bd](https://github.com/y3owk1n/neru/commit/342b0bdee2d67b530ec1fc1fa26acd5f7426b523))
* remove unneeded globals ([#194](https://github.com/y3owk1n/neru/issues/194)) ([4418fd3](https://github.com/y3owk1n/neru/commit/4418fd398751ba7837c9eb1355bc2d6f288686f7))
* update flake to support overlays [skip ci] ([#195](https://github.com/y3owk1n/neru/issues/195)) ([cea0a6e](https://github.com/y3owk1n/neru/commit/cea0a6ecac04fc4f942a089d1ebadee4706b677d))

## [1.10.2](https://github.com/y3owk1n/neru/compare/v1.10.1...v1.10.2) (2025-11-25)


### Bug Fixes

* **lifecycle:** ensure `handleScreenParametersChange` will refresh overlays including state and style ([#186](https://github.com/y3owk1n/neru/issues/186)) ([883a13a](https://github.com/y3owk1n/neru/commit/883a13a4294a878251d57a528f34f91e72183e5c))
* **logger:** remove noises that doesn't bring value for debugging ([#188](https://github.com/y3owk1n/neru/issues/188)) ([c119abf](https://github.com/y3owk1n/neru/commit/c119abfb5ff6fca588398cafb40de8429a96a940))

## [1.10.1](https://github.com/y3owk1n/neru/compare/v1.10.0...v1.10.1) (2025-11-24)


### Bug Fixes

* **metrics:** provide toggle to enable metrics collection, off by default ([#183](https://github.com/y3owk1n/neru/issues/183)) ([f7b6532](https://github.com/y3owk1n/neru/commit/f7b6532c5598a5a6c90472d234f537722bc4e7a7))
* more test to improve coverage ([#179](https://github.com/y3owk1n/neru/issues/179)) ([7b4d521](https://github.com/y3owk1n/neru/commit/7b4d52177f68f465e90b6cd25679206dc0a34f98))
* remove all `GetScrollableElements` ([#184](https://github.com/y3owk1n/neru/issues/184)) ([5340972](https://github.com/y3owk1n/neru/commit/53409728e4bb15c068d3eff3ea123ed1c93d33e6))
* standardize error handling and include `err113` lint ([#185](https://github.com/y3owk1n/neru/issues/185)) ([3d1888e](https://github.com/y3owk1n/neru/commit/3d1888e9f2a83f4b1fac759bef48c168e2b3b160))
* tighten golangci lint and refactoring variables ([#181](https://github.com/y3owk1n/neru/issues/181)) ([e570663](https://github.com/y3owk1n/neru/commit/e570663d5d5b31428417ce328c9654094421505a))

## [1.10.0](https://github.com/y3owk1n/neru/compare/v1.9.0...v1.10.0) (2025-11-23)


### Features

* **cli:** add --action flag for hints and grid commands ([#167](https://github.com/y3owk1n/neru/issues/167)) ([d41bc99](https://github.com/y3owk1n/neru/commit/d41bc99db5ff73cb28d9f94fcf89cbb35ed64c73))
* **config:** remove subgrid_enabled option and make subgrid always enabled ([#171](https://github.com/y3owk1n/neru/issues/171)) ([970962e](https://github.com/y3owk1n/neru/commit/970962ef6677fa803381c00fb3f9634bccd54d64))
* implement program wide DI and initial testing suite ([#175](https://github.com/y3owk1n/neru/issues/175)) ([bf29d4e](https://github.com/y3owk1n/neru/commit/bf29d4eb368be696d3b9116766e3b5cd49257fb3))


### Bug Fixes

* add IPC timeout with flags and 5 sec default ([#155](https://github.com/y3owk1n/neru/issues/155)) ([6e5bd24](https://github.com/y3owk1n/neru/commit/6e5bd24bc67f3b76623d83b29a51496543735bd6))
* allow smooth mouse movement ([#159](https://github.com/y3owk1n/neru/issues/159)) ([63cb580](https://github.com/y3owk1n/neru/commit/63cb580124ffa7628b7d26c3e280edc542f749ae))
* **config:** ensure reliable reload and improve startup validation UX ([#169](https://github.com/y3owk1n/neru/issues/169)) ([8127e49](https://github.com/y3owk1n/neru/commit/8127e49ad332d94ba2c1cd1dbe5493b4e29eba1d))
* do not restore cursor if switches to scroll action ([#152](https://github.com/y3owk1n/neru/issues/152)) ([d5ed1d5](https://github.com/y3owk1n/neru/commit/d5ed1d5d4c9eb46dd36c8dd2abbe32203bf9d3f5))
* domain based refactoring & update comments ([#157](https://github.com/y3owk1n/neru/issues/157)) ([b5d6c96](https://github.com/y3owk1n/neru/commit/b5d6c96f19747448f9df732cba67a814e56e57a7))
* enhance codebase robustness and error handling ([#165](https://github.com/y3owk1n/neru/issues/165)) ([b3e6188](https://github.com/y3owk1n/neru/commit/b3e6188f07a04cabf21073e606b1c8d0b171e615))
* ensure clean scroll context when switching mode ([#163](https://github.com/y3owk1n/neru/issues/163)) ([cd69912](https://github.com/y3owk1n/neru/commit/cd69912c18fb8ab01f9ff4d475e9fbb8ca6dcb4f))
* ensure just fmt pointing to new bridge location [skip ci] ([#162](https://github.com/y3owk1n/neru/issues/162)) ([1089e10](https://github.com/y3owk1n/neru/commit/1089e104ab8b460f377b4b4c674b40191e645cba))
* focus on performance optimisation ([#173](https://github.com/y3owk1n/neru/issues/173)) ([74b61f4](https://github.com/y3owk1n/neru/commit/74b61f4d320366c77ef077c7e1cf8051d53e7eaa))
* **grid:** move mouse to cell center when showing subgrid ([#172](https://github.com/y3owk1n/neru/issues/172)) ([bcedcd0](https://github.com/y3owk1n/neru/commit/bcedcd05f7ebaed81387af110dc8659886de1c45))
* **hints:** prevent cursor restoration during hint mode transitions ([#170](https://github.com/y3owk1n/neru/issues/170)) ([83922f0](https://github.com/y3owk1n/neru/commit/83922f08da64a2a17ea30ea54a4e68bf71514c22))
* improve godoc and remove noises for obvious or not needed comments [skip ci] ([#164](https://github.com/y3owk1n/neru/issues/164)) ([3a3c2b2](https://github.com/y3owk1n/neru/commit/3a3c2b255968eb2c432cd228f71f8060318d16e4))
* improve logging and add config dumps ([#154](https://github.com/y3owk1n/neru/issues/154)) ([bc99f53](https://github.com/y3owk1n/neru/commit/bc99f53f0514cbdd03bd7b760e902e30af82ed6e))
* make uuid direct in go.mod ([#176](https://github.com/y3owk1n/neru/issues/176)) ([bb2bbe2](https://github.com/y3owk1n/neru/commit/bb2bbe2e0b2e910257f7528f71514bf6ccfe917c))
* **modes:** reset cursor state when exiting scroll mode via ESC ([#174](https://github.com/y3owk1n/neru/issues/174)) ([12f2124](https://github.com/y3owk1n/neru/commit/12f2124eb91622ac4bcbbeebb4716b882e2d0d12))
* more tests ([#177](https://github.com/y3owk1n/neru/issues/177)) ([a019a53](https://github.com/y3owk1n/neru/commit/a019a53d64fdf9cf4b08b4c064bea1e1633c39e1))
* remove `:` from exec ([#168](https://github.com/y3owk1n/neru/issues/168)) ([385f2ce](https://github.com/y3owk1n/neru/commit/385f2ce5307b64a25e555c4fdca5f20f02b84610))
* restructure the codebase to be more concise ([#161](https://github.com/y3owk1n/neru/issues/161)) ([a089c13](https://github.com/y3owk1n/neru/commit/a089c13f100299e7d53bfe8007fef90770b52b54))
* use faster default smooth cursor for config ([#160](https://github.com/y3owk1n/neru/issues/160)) ([97c8af7](https://github.com/y3owk1n/neru/commit/97c8af711abab4e3c59bc3faed3e1e7624073e9f))

## [1.9.0](https://github.com/y3owk1n/neru/compare/v1.8.0...v1.9.0) (2025-11-16)


### Features

* implement restore cursor after escape mode ([#150](https://github.com/y3owk1n/neru/issues/150)) ([131570f](https://github.com/y3owk1n/neru/commit/131570f93173af22f6532e7d493e04713494c92f))

## [1.8.0](https://github.com/y3owk1n/neru/compare/v1.7.1...v1.8.0) (2025-11-16)


### Features

* add `action` cli that act on current cursor position ([#126](https://github.com/y3owk1n/neru/issues/126)) ([52aaba6](https://github.com/y3owk1n/neru/commit/52aaba6c32cbabb68f294f7f3773d46a2b0ab50d))
* add submode for action that is configurable and allow to &lt;tab&gt; through ([#144](https://github.com/y3owk1n/neru/issues/144)) ([770fc42](https://github.com/y3owk1n/neru/commit/770fc4256ccf24bdc79a83be16957b8cdacda198))
* allow different action colors configuration for grid, same as hints ([#129](https://github.com/y3owk1n/neru/issues/129)) ([61307c8](https://github.com/y3owk1n/neru/commit/61307c8ebb6f5d029fb49d4663fb9ade892bd83e))
* centralize overlay into a single manager and window ([#146](https://github.com/y3owk1n/neru/issues/146)) ([70c4fbe](https://github.com/y3owk1n/neru/commit/70c4fbecba67a794229458f03b023cb3a0a38a3f))
* grid based navigation mode ([#111](https://github.com/y3owk1n/neru/issues/111)) ([441192b](https://github.com/y3owk1n/neru/commit/441192bde26215ec873ef41204e389eaabfeef29))
* **grid:** optimize for square cells across all screen types ([#122](https://github.com/y3owk1n/neru/issues/122)) ([d40d990](https://github.com/y3owk1n/neru/commit/d40d9908e397dee095d5fcde415add9efa382467))
* simplify actions ([#141](https://github.com/y3owk1n/neru/issues/141)) ([49629ff](https://github.com/y3owk1n/neru/commit/49629ff9bfe32bd2183510b767581f7f31176138))


### Bug Fixes

* add missing grid cli for various actions ([#125](https://github.com/y3owk1n/neru/issues/125)) ([c92d09e](https://github.com/y3owk1n/neru/commit/c92d09e941eed56dace5fa26e0449f5b1f9f9251))
* add more loggings throughout the program for better viewabilitiy ([#130](https://github.com/y3owk1n/neru/issues/130)) ([a6ab8d7](https://github.com/y3owk1n/neru/commit/a6ab8d7ea6437d795c57fa7bc2e8ec72e9696238))
* allow hiding unmatched in grid ([#113](https://github.com/y3owk1n/neru/issues/113)) ([59bcca6](https://github.com/y3owk1n/neru/commit/59bcca60a139fe102537c56bf9857d538a6dd511))
* do not clear hintOverlay when cleaning up grid ([#142](https://github.com/y3owk1n/neru/issues/142)) ([d31648f](https://github.com/y3owk1n/neru/commit/d31648f75957d38033cd7c496386c528f070e146))
* ensure backspace can successfully return back to main grid with state ([#136](https://github.com/y3owk1n/neru/issues/136)) ([ae139b1](https://github.com/y3owk1n/neru/commit/ae139b1ec4d996e3c8846ab3626469e73c32a48c))
* ensure different screen sizes and resolution gets the best grid ([#115](https://github.com/y3owk1n/neru/issues/115)) ([6016fce](https://github.com/y3owk1n/neru/commit/6016fce12d2fbba894193a51733f06cfe12419cb))
* ensure grid and hint dont sleep when refresh overlays ([#124](https://github.com/y3owk1n/neru/issues/124)) ([e35c486](https://github.com/y3owk1n/neru/commit/e35c486ff5eb22390be0fcf5bb44850885f4ddfe))
* ensure grid is clicking on absolute point, not relative points ([#118](https://github.com/y3owk1n/neru/issues/118)) ([c08b2a9](https://github.com/y3owk1n/neru/commit/c08b2a95473dd04c045d2f45b47cb2d1342acc5f))
* ensure hints working across multi displays ([#117](https://github.com/y3owk1n/neru/issues/117)) ([29cf0cb](https://github.com/y3owk1n/neru/commit/29cf0cb6dea89d569f4411826bdab8498cd587b4))
* **grid:** only call `ResizeToActiveScreen` when it is needed, not every activation ([#123](https://github.com/y3owk1n/neru/issues/123)) ([856f0b6](https://github.com/y3owk1n/neru/commit/856f0b6a9098dab18a37bc612b9fd124ebdb7ae5))
* improve ci for formatting, linting and vetting go and objc files ([#149](https://github.com/y3owk1n/neru/issues/149)) ([4d09a16](https://github.com/y3owk1n/neru/commit/4d09a167f3a50d331a2c397531c0e1085be2bc12))
* improve linting with more checks ([#147](https://github.com/y3owk1n/neru/issues/147)) ([6091077](https://github.com/y3owk1n/neru/commit/609107742cfe8f7ff40e959542161dd87c9d1e37))
* improve log retention with rotation with more configurable options ([#145](https://github.com/y3owk1n/neru/issues/145)) ([87a85e7](https://github.com/y3owk1n/neru/commit/87a85e73d525f5bf761f765608ce4bd4dee32690))
* improve matched_text highlihts to only highlight the prefix text ([#137](https://github.com/y3owk1n/neru/issues/137)) ([6d6e639](https://github.com/y3owk1n/neru/commit/6d6e639e664a119c01f83fbe01b9294325e44d38))
* improve perf for grid by caching the labels plus more optim ([#139](https://github.com/y3owk1n/neru/issues/139)) ([41fc4ed](https://github.com/y3owk1n/neru/commit/41fc4ed1893a1bb10ff9b87b951bf02de5c04145))
* improve resize callback handling for better UX ([#132](https://github.com/y3owk1n/neru/issues/132)) ([38dbdd9](https://github.com/y3owk1n/neru/commit/38dbdd9d1704b04dd3f3139d42c5db80b93fb608))
* make actions point based instead of element based ([#110](https://github.com/y3owk1n/neru/issues/110)) ([472a390](https://github.com/y3owk1n/neru/commit/472a39011d28c845b16faa6637bb2302076d9df6))
* make grids more predictable than always linearly showing the labels ([#131](https://github.com/y3owk1n/neru/issues/131)) ([808ca14](https://github.com/y3owk1n/neru/commit/808ca14a73d1b9720e11c4dea73c041194e9e7ae))
* more improvements on linting configuration and fixes ([#148](https://github.com/y3owk1n/neru/issues/148)) ([80e0544](https://github.com/y3owk1n/neru/commit/80e054476789909336d2d3db3e8901608a86b8f3))
* more perf for grids and hints ([#140](https://github.com/y3owk1n/neru/issues/140)) ([013025c](https://github.com/y3owk1n/neru/commit/013025c6bbd52ae02c5fad82d6b036127bfb2e2b))
* only use default hotkey when not configured ([#143](https://github.com/y3owk1n/neru/issues/143)) ([f6629cf](https://github.com/y3owk1n/neru/commit/f6629cf16b2af6c373b072a26e83ff8b0ff0cf79))
* react to screen changes and support extended displays for grid ([#116](https://github.com/y3owk1n/neru/issues/116)) ([1fd81c2](https://github.com/y3owk1n/neru/commit/1fd81c27e33d3c16854cf039be516cfe7e1ec02e))
* refactoring and move domain based implementation to internals ([#108](https://github.com/y3owk1n/neru/issues/108)) ([9675949](https://github.com/y3owk1n/neru/commit/96759497600c02b732e4f9273873b93a4c4aac50))
* remove subgrid cell and row config, as we are fixing it to square 3x3 ([#127](https://github.com/y3owk1n/neru/issues/127)) ([56d89d2](https://github.com/y3owk1n/neru/commit/56d89d2de225d8b0bbdfe177c5440b3226923f26))
* restrict keys to only available cells ([#114](https://github.com/y3owk1n/neru/issues/114)) ([d819d72](https://github.com/y3owk1n/neru/commit/d819d7278c4642a0f64af7b74582de44fccb2ad0))
* restructure config and move ax related to hints section instead ([#128](https://github.com/y3owk1n/neru/issues/128)) ([a9947dc](https://github.com/y3owk1n/neru/commit/a9947dcba9c6e8331980c32a4e1e00973539064a))
* separated restore cursor for grid ([#112](https://github.com/y3owk1n/neru/issues/112)) ([f91567f](https://github.com/y3owk1n/neru/commit/f91567f59ee93f12c2a6111f2d08f8cccb23edb4))
* slightly improve memory for overlay.m ([#138](https://github.com/y3owk1n/neru/issues/138)) ([84bd351](https://github.com/y3owk1n/neru/commit/84bd3519fac4883eb1b562d605693c1bdc96252d))
* update default values ([#119](https://github.com/y3owk1n/neru/issues/119)) ([7a946bb](https://github.com/y3owk1n/neru/commit/7a946bbe1cdd3a667f8d2204fed51381b2f95770))

## [1.7.1](https://github.com/y3owk1n/neru/compare/v1.7.0...v1.7.1) (2025-11-09)


### Bug Fixes

* ensure less memory leaks and crashes in objc ([#106](https://github.com/y3owk1n/neru/issues/106)) ([75f521d](https://github.com/y3owk1n/neru/commit/75f521d18f94c6d476239084e069154e4a3c7cd3))

## [1.7.0](https://github.com/y3owk1n/neru/compare/v1.6.0...v1.7.0) (2025-11-09)


### Features

* implements `triple click` and simple `drag and drop` with mouse down and mouse up on a target ([#102](https://github.com/y3owk1n/neru/issues/102)) ([ee89ce1](https://github.com/y3owk1n/neru/commit/ee89ce121d3d77e4024b686c1e7769954f278cd2))
* more robust cli and IPC handling + flexibility in hotkey mappings ([#103](https://github.com/y3owk1n/neru/issues/103)) ([e1eefbe](https://github.com/y3owk1n/neru/commit/e1eefbe31ab2aad9ca9fcaf46a6bc858fa2a8e91))


### Bug Fixes

* add version copy for systray ([#92](https://github.com/y3owk1n/neru/issues/92)) ([2e7242b](https://github.com/y3owk1n/neru/commit/2e7242b178c075190f402f00110d5280f6036769))
* allow &lt;tab&gt; key to toggle between scroll hint and scroll mode ([#87](https://github.com/y3owk1n/neru/issues/87)) ([5fa4c15](https://github.com/y3owk1n/neru/commit/5fa4c1554f222756811e792648afddb5708938a5))
* allow &lt;tab&gt; to switch between hints and hints_action ([#93](https://github.com/y3owk1n/neru/issues/93)) ([44ef64e](https://github.com/y3owk1n/neru/commit/44ef64ef6d75096530c52dfd0ebc2382a3205773))
* allow scroll hints styles to be configurable ([#88](https://github.com/y3owk1n/neru/issues/88)) ([84e087c](https://github.com/y3owk1n/neru/commit/84e087ca27a072df9be6366a14117650f87f1f56))
* auto mouse_up calls after mouse_down ([#104](https://github.com/y3owk1n/neru/issues/104)) ([f789391](https://github.com/y3owk1n/neru/commit/f7893910e3e18fdc4924f378bc47a02e0607186f))
* chill `shouldIncludeElement` checks ([#96](https://github.com/y3owk1n/neru/issues/96)) ([3141ace](https://github.com/y3owk1n/neru/commit/3141ace32f747417b6e0102a40307ced1ab6c051))
* ensure `status` command shows the right message when using default ([#91](https://github.com/y3owk1n/neru/issues/91)) ([4873616](https://github.com/y3owk1n/neru/commit/48736165cf2a99dee70464b51bd32f492e64a32d))
* ensure to init the same style for default scrol hints ([#89](https://github.com/y3owk1n/neru/issues/89)) ([0e0fc86](https://github.com/y3owk1n/neru/commit/0e0fc8695e0f227f4a7d784728a0cd734442643b))
* implements `IsMissionControlActive` to only show hints for mission control when active ([#95](https://github.com/y3owk1n/neru/issues/95)) ([9ac2295](https://github.com/y3owk1n/neru/commit/9ac2295db8757f064d3aa2b8c405913cd0b345d8))
* make scroll configuration easier and put everything in pixel ([#90](https://github.com/y3owk1n/neru/issues/90)) ([401da6b](https://github.com/y3owk1n/neru/commit/401da6b26916814a576df61c89d52bcf179f44fa))
* more refactor for main package ([#99](https://github.com/y3owk1n/neru/issues/99)) ([ed1c635](https://github.com/y3owk1n/neru/commit/ed1c635f9f2d53f7f88a30a976d0cfe601c25925))
* nicer color for matched texts in hint ([#100](https://github.com/y3owk1n/neru/issues/100)) ([ba7e3c9](https://github.com/y3owk1n/neru/commit/ba7e3c944e31956a9a2d2f29ed57d990c40b4bbd))
* refactor `main.go` and split them out, also update build command ([#98](https://github.com/y3owk1n/neru/issues/98)) ([2e98331](https://github.com/y3owk1n/neru/commit/2e983316818e7d5393a3fea32db0c07d1dcc8ec5))
* simpler scroll mechanism ([#85](https://github.com/y3owk1n/neru/issues/85)) ([edd608f](https://github.com/y3owk1n/neru/commit/edd608f60a18c9ac601e471c40aa7bb44ddf69dc))
* vertical action menu without magic heuristic numbers ([#101](https://github.com/y3owk1n/neru/issues/101)) ([9c2405d](https://github.com/y3owk1n/neru/commit/9c2405d6bb784917e726bad72111446a7880399b))
* wrong key for `scroll_step_full` in default config [skip ci] ([#94](https://github.com/y3owk1n/neru/issues/94)) ([c15e203](https://github.com/y3owk1n/neru/commit/c15e203b6ffb909957a8c8c822d7a1ffa65c30da))

## [1.6.0](https://github.com/y3owk1n/neru/compare/v1.5.1...v1.6.0) (2025-11-07)


### Features

* add more actions to systray ([#83](https://github.com/y3owk1n/neru/issues/83)) ([af3e11d](https://github.com/y3owk1n/neru/commit/af3e11d3897372ff0441d81642825ee9d91fc958))
* add more actions to systray menu for Neru ([#76](https://github.com/y3owk1n/neru/issues/76)) ([5c121db](https://github.com/y3owk1n/neru/commit/5c121db03e4b66e4e99e74f32b8375a21a079d84))
* allow to bypass heuristic checks for scrollable and clickable ([#81](https://github.com/y3owk1n/neru/issues/81)) ([60af71b](https://github.com/y3owk1n/neru/commit/60af71b69ecfb9771daac45504911afc2fa29318))
* also allow per-app ignore checks ([2803d0d](https://github.com/y3owk1n/neru/commit/2803d0d0b439386f465e99f48e96786aca2bf14d))
* make scroll areas dynamic with available areas ([#79](https://github.com/y3owk1n/neru/issues/79)) ([bded86e](https://github.com/y3owk1n/neru/commit/bded86e4e2492cc9748a4fb16a0664156c279982))
* revamp hotkey to support custom bash script and IPC calls ([#82](https://github.com/y3owk1n/neru/issues/82)) ([09633de](https://github.com/y3owk1n/neru/commit/09633def7a623668a87a3548a85795b8fdf978e7))
* split out electron, chromium and firefox supports ([#74](https://github.com/y3owk1n/neru/issues/74)) ([6b842f6](https://github.com/y3owk1n/neru/commit/6b842f61410b961206472e835d3044b798348e31))
* use app watcher to enable electron accessibility ([#73](https://github.com/y3owk1n/neru/issues/73)) ([2b9e0e5](https://github.com/y3owk1n/neru/commit/2b9e0e5f7cde5a3c7013c9bda5e0fe715d970c88))


### Bug Fixes

* add conditional parallelize for tree building ([#72](https://github.com/y3owk1n/neru/issues/72)) ([21c06aa](https://github.com/y3owk1n/neru/commit/21c06aa204abcad6e52cd681a2cb54f1f2a7f5b3))
* always force to US keyboard ([#75](https://github.com/y3owk1n/neru/issues/75)) ([a76b29f](https://github.com/y3owk1n/neru/commit/a76b29f8dc0937468dece6341df9bcf8c98e91b4))
* avoid memory leak and proper cleanups ([#80](https://github.com/y3owk1n/neru/issues/80)) ([1845299](https://github.com/y3owk1n/neru/commit/18452998f3fa05e45d46b0eb5b07a9235524a87d))
* centralize app watcher into single instance ([#78](https://github.com/y3owk1n/neru/issues/78)) ([b81a7c0](https://github.com/y3owk1n/neru/commit/b81a7c00f71e50fec7b26923cd2fe045c67bc7f8))
* move timer based watcher for hotkeys registration to app watcher ([#77](https://github.com/y3owk1n/neru/issues/77)) ([ae4e6cd](https://github.com/y3owk1n/neru/commit/ae4e6cd1eadbed5debb9c3ce355f9363b035b28a))
* removing maxDepth checks ([#70](https://github.com/y3owk1n/neru/issues/70)) ([53e0557](https://github.com/y3owk1n/neru/commit/53e0557552052b804427f859dca430e2608bcec2))

## [1.5.1](https://github.com/y3owk1n/neru/compare/v1.5.0...v1.5.1) (2025-11-06)


### Bug Fixes

* add defaults to the config to support launch on bundle start ([#67](https://github.com/y3owk1n/neru/issues/67)) ([30049e0](https://github.com/y3owk1n/neru/commit/30049e031853f65d661db2758437f3b05687b343))
* root cmd to auto launch when in app bundle ([#65](https://github.com/y3owk1n/neru/issues/65)) ([0af1e45](https://github.com/y3owk1n/neru/commit/0af1e45d382c2a0d0701b8268db1e016ae6456fc))

## [1.5.0](https://github.com/y3owk1n/neru/compare/v1.4.0...v1.5.0) (2025-11-06)


### Features

* allow configurable additional targets for menubar by bundle IDs ([#60](https://github.com/y3owk1n/neru/issues/60)) ([bca0da2](https://github.com/y3owk1n/neru/commit/bca0da2b8399931413a0a21c578b9ce449333325))
* implement bundle to work locally ([#62](https://github.com/y3owk1n/neru/issues/62)) ([7f18d45](https://github.com/y3owk1n/neru/commit/7f18d4540416d81b01795145c9bdfb82ba02c915))


### Bug Fixes

* add cache for elements and improve tree walking duration ([#58](https://github.com/y3owk1n/neru/issues/58)) ([22b1fa3](https://github.com/y3owk1n/neru/commit/22b1fa38d94908416f7213392dc65ddc1d589a98))
* allow 3 characters for maxHints ([#63](https://github.com/y3owk1n/neru/issues/63)) ([641c2b9](https://github.com/y3owk1n/neru/commit/641c2b9b127b0fecede934ed8062e0cb1da258bf))
* no need to check isEnabled in go code ([#59](https://github.com/y3owk1n/neru/issues/59)) ([ce753d9](https://github.com/y3owk1n/neru/commit/ce753d99a7bac47e4cc35465939b2ed8c70a6877))
* optimize tree building and element finding with parallelization and simple ttl caching ([#54](https://github.com/y3owk1n/neru/issues/54)) ([008f827](https://github.com/y3owk1n/neru/commit/008f827e003cbcc3ef8f62e41c1140a909fd887f))
* remove `isclickable` and `isscrollable` proxy and call it directly ([#56](https://github.com/y3owk1n/neru/issues/56)) ([e94de63](https://github.com/y3owk1n/neru/commit/e94de63765af66ca361fd2a6ae7ffe20f961f8f5))
* remove configurable maxHints and derive it from `hintChars` ([#61](https://github.com/y3owk1n/neru/issues/61)) ([3745e68](https://github.com/y3owk1n/neru/commit/3745e68107e847025c689945fbafe5df223fa20f))
* replace complex `visibleChildren` logic with `AXVisibleRow` detection ([#57](https://github.com/y3owk1n/neru/issues/57)) ([ac896fb](https://github.com/y3owk1n/neru/commit/ac896fba19c20126f5bcfec30e554bcf06fccb43))

## [1.4.0](https://github.com/y3owk1n/neru/compare/v1.3.0...v1.4.0) (2025-11-04)


### Features

* add notification center hints (configurable) ([#49](https://github.com/y3owk1n/neru/issues/49)) ([5e28692](https://github.com/y3owk1n/neru/commit/5e2869297b83086e6a992a61750f9c65723038f8))
* update branding to `neru` ([#52](https://github.com/y3owk1n/neru/issues/52)) ([7f9922b](https://github.com/y3owk1n/neru/commit/7f9922b0c555814a9bac0ba6499979f1b5981374))


### Bug Fixes

* better heuristic for clickable detection ([#51](https://github.com/y3owk1n/neru/issues/51)) ([f8767af](https://github.com/y3owk1n/neru/commit/f8767af40078a0a4e08705f15e2a51589c681c6b))

## [1.3.0](https://github.com/y3owk1n/neru/compare/v1.2.0...v1.3.0) (2025-11-03)


### Features

* allow configuration for restore cursor position ([#47](https://github.com/y3owk1n/neru/issues/47)) ([d5e5d87](https://github.com/y3owk1n/neru/commit/d5e5d87d46b0ed79407a348d83125900471a65a7))
* new action to move mouse to a position ([#46](https://github.com/y3owk1n/neru/issues/46)) ([9efc9eb](https://github.com/y3owk1n/neru/commit/9efc9eb52d35e6048b1c075824f033dd4fb6356e))


### Bug Fixes

* chromium support fix ([#43](https://github.com/y3owk1n/neru/issues/43)) ([f8c8463](https://github.com/y3owk1n/neru/commit/f8c84635fdf49c1863ff1cd518778649a0f49c63))
* replace all click actions to use actual mouse click rather than accessibility ([#45](https://github.com/y3owk1n/neru/issues/45)) ([7ebfaef](https://github.com/y3owk1n/neru/commit/7ebfaefc6a557805740231626890d030ae1d2c36))

## [1.2.0](https://github.com/y3owk1n/neru/compare/v1.1.1...v1.2.0) (2025-11-03)


### Features

* add occlusion detection with Dock exception ([#34](https://github.com/y3owk1n/neru/issues/34)) ([1d4146f](https://github.com/y3owk1n/neru/commit/1d4146ff44da7c114e4219b9d629ac6971355ada))


### Bug Fixes

* apply heuristic checks for clickable elements ([#38](https://github.com/y3owk1n/neru/issues/38)) ([f6be55d](https://github.com/y3owk1n/neru/commit/f6be55d4105c6c57844e5f02360983fd7c132f79))
* dynamically add menubar and dock roles when enabled ([#37](https://github.com/y3owk1n/neru/issues/37)) ([ab53a03](https://github.com/y3owk1n/neru/commit/ab53a0367724c951f7b27e43f5460b1e31e38809))
* properly check for electron with dynamic maxDepth ([#36](https://github.com/y3owk1n/neru/issues/36)) ([a10bdf7](https://github.com/y3owk1n/neru/commit/a10bdf741387e6b6965ba901093167a7a2b0419d))

## [1.1.1](https://github.com/y3owk1n/neru/compare/v1.1.0...v1.1.1) (2025-11-02)


### Bug Fixes

* ensure dock getting hints and does not crash the program ([#28](https://github.com/y3owk1n/neru/issues/28)) ([b572f58](https://github.com/y3owk1n/neru/commit/b572f58d04a11b47b686da58f99113e5b5c5ea51))
* improve large list traversal with progressive checks ([#30](https://github.com/y3owk1n/neru/issues/30)) ([5c3a0e3](https://github.com/y3owk1n/neru/commit/5c3a0e3aff9a02e5f7d78a7bf3bcc6f5006de7a7))
* move around config keys to places that make more sense ([#31](https://github.com/y3owk1n/neru/issues/31)) ([a929ec6](https://github.com/y3owk1n/neru/commit/a929ec6a52b0d6cee2762a536c5b6486104a8b49))
* standardize rect query and do not consider padding for bounds ([#32](https://github.com/y3owk1n/neru/issues/32)) ([fff37f5](https://github.com/y3owk1n/neru/commit/fff37f512e499d122f0df9c6f405325187f5afb6))

## [1.1.0](https://github.com/y3owk1n/neru/compare/v1.0.3...v1.1.0) (2025-11-02)


### Features

* add app exclusions ([#25](https://github.com/y3owk1n/neru/issues/25)) ([03a1c9d](https://github.com/y3owk1n/neru/commit/03a1c9de70086a220b28cdf8fd3eda8324dc898c))


### Bug Fixes

* auto deregister hotkeys when focused app is excluded ([#26](https://github.com/y3owk1n/neru/issues/26)) ([b5811ef](https://github.com/y3owk1n/neru/commit/b5811ef03354f9e6a1eddf87f29f842700f56113))
* ensure we can activate other modes when in a mode ([#21](https://github.com/y3owk1n/neru/issues/21)) ([5f8e29e](https://github.com/y3owk1n/neru/commit/5f8e29eef9eb63be18891f7434e84a707380102d))
* make action hints style configurable to be visually difference ([#22](https://github.com/y3owk1n/neru/issues/22)) ([8510d03](https://github.com/y3owk1n/neru/commit/8510d030828bd8e2fc7bd6377f8b7717339043f6))
* remove clickable role injection ([#19](https://github.com/y3owk1n/neru/issues/19)) ([707eb8d](https://github.com/y3owk1n/neru/commit/707eb8d184249554b3e02a5c006f51fb70bd57e3))
* remove numeric hint, feels useless ([#24](https://github.com/y3owk1n/neru/issues/24)) ([8db6945](https://github.com/y3owk1n/neru/commit/8db694565e762a8a6b29e17e921f989732255bda))

## [1.0.3](https://github.com/y3owk1n/neru/compare/v1.0.2...v1.0.3) (2025-11-01)


### Bug Fixes

* real electron support (mess) ([#15](https://github.com/y3owk1n/neru/issues/15)) ([6c43bc1](https://github.com/y3owk1n/neru/commit/6c43bc17278f9ba23c3728a3af55b8e7567d5842))

## [1.0.2](https://github.com/y3owk1n/neru/compare/v1.0.1...v1.0.2) (2025-11-01)


### Bug Fixes

* allow to unset global hotkeys ([#10](https://github.com/y3owk1n/neru/issues/10)) ([a0fc0bf](https://github.com/y3owk1n/neru/commit/a0fc0bfec23673e07b9981fdf2b55a2a9c3ce4ab))
* ensure correct config exposes to `status` command ([#8](https://github.com/y3owk1n/neru/issues/8)) ([f2e3f1e](https://github.com/y3owk1n/neru/commit/f2e3f1ead92dc412bddabb0082bd0f851a3eeb4e))
* remove reload config ([#11](https://github.com/y3owk1n/neru/issues/11)) ([a493743](https://github.com/y3owk1n/neru/commit/a4937433777f40aee7ced39653aa168a4f738020))
* remove root run and requires `launch` command to start daemon ([#12](https://github.com/y3owk1n/neru/issues/12)) ([efbf00a](https://github.com/y3owk1n/neru/commit/efbf00a88388cd66618ec8fe79f69ce117728902))

## [1.0.1](https://github.com/y3owk1n/neru/compare/v1.0.0...v1.0.1) (2025-11-01)


### Bug Fixes

* ensure action to run with `cgo` enabled ([#6](https://github.com/y3owk1n/neru/issues/6)) ([0963c66](https://github.com/y3owk1n/neru/commit/0963c66e5ce204048f91c06ffedf20fec572f37f))
* ensure checking from ./bin instead of ./build ([#4](https://github.com/y3owk1n/neru/issues/4)) ([8ee6942](https://github.com/y3owk1n/neru/commit/8ee6942ab960d81a0b3f3409443cbd076162d3e8))

## 1.0.0 (2025-11-01)


### Features

* actually implement middle click ([3783a60](https://github.com/y3owk1n/neru/commit/3783a6008ebfc0aad4718d4bc151f8e2ee58d1cb))
* add ci ([#1](https://github.com/y3owk1n/neru/issues/1)) ([0aab5c0](https://github.com/y3owk1n/neru/commit/0aab5c0e0d23f8c76f8b116e777cdd04fc05f239))
* add hint support for dock and menubar ([7c08d53](https://github.com/y3owk1n/neru/commit/7c08d533304fffa8eafccde51bffd8a31789161e))
* allow additional clickable roles in config ([f893bb4](https://github.com/y3owk1n/neru/commit/f893bb4fe3da2680cf01ea4a369b66e7cfad22f2))
* better hints ([4685a7f](https://github.com/y3owk1n/neru/commit/4685a7f1e219cc73f1673192a915afdaa4142746))
* init project with implementation ([43d255e](https://github.com/y3owk1n/neru/commit/43d255ee3995f4dbaea09ab5c75c5eeb6454a404))
* initial try to support electron ([86db6f7](https://github.com/y3owk1n/neru/commit/86db6f7611b7059fd54827cf87bf8a2e74ed809a))
* more hint modes ([3badbbb](https://github.com/y3owk1n/neru/commit/3badbbb22254ed7a1342ddf1f895eeb21957d1e1))
* nicer action hints ([2a712b0](https://github.com/y3owk1n/neru/commit/2a712b0b71bae4aa7a9d4ef54c799cac0ca0d7df))
* nicer hint with arrow ([e83c5b8](https://github.com/y3owk1n/neru/commit/e83c5b86a72acb9a2008d79fcf6fd9a135170c03))
* only check visible child for ax ([2c1252b](https://github.com/y3owk1n/neru/commit/2c1252b79a7229d81854aaebebe7178f60ab8b27))
* support `-v` and `--version` ([ba29ea1](https://github.com/y3owk1n/neru/commit/ba29ea183b6fbb5ecb48e2d865037378a4afaf35))
* support backspace to go back during hint mode ([8399942](https://github.com/y3owk1n/neru/commit/8399942e996f0d192478de8bc34eb508cfcb4df5))
* support global and per-app ax roles ([677e1c4](https://github.com/y3owk1n/neru/commit/677e1c4e3f4f7bbd63aa2ac9087ed26ba012204c))
* switch to cobra-cli with IPC socket for normal actions ([958989e](https://github.com/y3owk1n/neru/commit/958989e21f325fe30c85d27cd5721d9b6b9df426))


### Bug Fixes

* actually properly support chrome and electron ([5f6ec2d](https://github.com/y3owk1n/neru/commit/5f6ec2d22aa0d3893894507ec6db3be4e64d52b6))
* add fallback and validation for empty hint_characters ([36b8c64](https://github.com/y3owk1n/neru/commit/36b8c645ba5ea29953946201e76d6dda3a864067))
* configurable roles for scroll and hint ([735c98c](https://github.com/y3owk1n/neru/commit/735c98ceffe8a60392467b462ba8b686940f4327))
* ensure config for hint styles are passed through ([8679355](https://github.com/y3owk1n/neru/commit/867935560a17f9d2fbce1978ee581dfda9fddae3))
* ensure event loop runs in main thread ([6826fdb](https://github.com/y3owk1n/neru/commit/6826fdb05e6b9373135562d7f6bdb38e21d35ad7))
* ensure to flush event after clicks ([cb1d5ab](https://github.com/y3owk1n/neru/commit/cb1d5ab5c7cf4cdbf5010c87576755752eb48f09))
* explicit validation for scrollAreaByNumber ([bdbce7f](https://github.com/y3owk1n/neru/commit/bdbce7f4992d728b8ab583ffa840245925b8654b))
* fallback to actual click if press action failed ([e186bb1](https://github.com/y3owk1n/neru/commit/e186bb1dad3d41f81ef0c9352e963ca1be555b03))
* make matched hint color text configurable ([fd0980f](https://github.com/y3owk1n/neru/commit/fd0980f9ddd18de75e5e2fc7e09182731aab683b))
* make sure `ctrl-c` actually kills the program ([a566cf9](https://github.com/y3owk1n/neru/commit/a566cf958db4441399df4a446b45b63b69015245))
* more logs for additional accessibility ([407f992](https://github.com/y3owk1n/neru/commit/407f99273a2c9f4c03455482d2f5aedefe29556f))
* refactor scroll magic numbers to be constants ([521df2a](https://github.com/y3owk1n/neru/commit/521df2acfd3e94ea1007b341773d7bbc8ce86365))
* remove `escape` mapping ([a795e2b](https://github.com/y3owk1n/neru/commit/a795e2bfb2d15fd154578d575761210c35f470db))
* remove action mapping from config ([6974c7d](https://github.com/y3owk1n/neru/commit/6974c7db0ce742e4fafa43ef3e3d9ff002f5d95e))
* remove stupid animations ([97a390c](https://github.com/y3owk1n/neru/commit/97a390c1734f5fa86ee6c9928c5c489bf7ce4247))
* remove unneeded smoothscroll function ([fb77bdc](https://github.com/y3owk1n/neru/commit/fb77bdc4163b6568e9dff8647485d74b3de37d2c))
* remove unused config ([23df329](https://github.com/y3owk1n/neru/commit/23df3293eae53f1f542aa5c26f0abf2a680bd51f))
* some improvement for pre-production ([b0e5a79](https://github.com/y3owk1n/neru/commit/b0e5a79cb3fac447482d50058f165c6492dcaeff))
* sort of working scroll mechanism ([cd4376a](https://github.com/y3owk1n/neru/commit/cd4376a83ffb5f6910d8e68f3fc423d32d098b03))
* support 3 characters hint without clashes ([7120ded](https://github.com/y3owk1n/neru/commit/7120ded044132cfe155665d5cfa70122201dea11))
