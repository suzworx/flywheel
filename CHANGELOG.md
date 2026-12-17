# Changelog

## [0.89.0](https://github.com/suzworx/flywheel/compare/v0.88.4...v0.89.0) (2026-12-17)


### Features

* flywheel desktop, a conversational window over the flywheel harness ([#1037](https://github.com/suzworx/flywheel/issues/1037)) ([a762ab9](https://github.com/suzworx/flywheel/commit/a762ab90803aac58ea84ce3cfae082fa13c9412b))


### Bug Fixes

* the main-checkout owns attribution fails closed without a readable run file ([#1054](https://github.com/suzworx/flywheel/issues/1054)) ([06e7ecb](https://github.com/suzworx/flywheel/commit/06e7ecbf2f077b142f101faf4792cb69faa6e898))

## [0.88.4](https://github.com/suzworx/flywheel/compare/v0.88.3...v0.88.4) (2026-12-17)


### Bug Fixes

* land --merge ignores untracked files in the integration checkout ([#1044](https://github.com/suzworx/flywheel/issues/1044)) ([66c6e2f](https://github.com/suzworx/flywheel/commit/66c6e2f7ff5934609d372bc6b3b2b981872e01a1))

## [0.88.3](https://github.com/suzworx/flywheel/compare/v0.88.2...v0.88.3) (2026-12-17)


### Documentation

* the workshop rules are WS1-WS6, so W1 names only the verify rule ([#1046](https://github.com/suzworx/flywheel/issues/1046)) ([3258143](https://github.com/suzworx/flywheel/commit/325814393e2136806340a9f6d08fc161dade6d39)), refs [#1043](https://github.com/suzworx/flywheel/issues/1043)

## [0.88.2](https://github.com/suzworx/flywheel/compare/v0.88.1...v0.88.2) (2026-12-17)


### Bug Fixes

* a sibling worktree's change no run of the unit names is attributed, not outside ([#1040](https://github.com/suzworx/flywheel/issues/1040)) ([fb5daa6](https://github.com/suzworx/flywheel/commit/fb5daa6a3b8f9c78d3e41e37f73d64bbd6eb6a0f)), refs [#1039](https://github.com/suzworx/flywheel/issues/1039)

## [0.88.1](https://github.com/suzworx/flywheel/compare/v0.88.0...v0.88.1) (2026-12-17)


### Bug Fixes

* a refused browser or desktop step exits 6 and is recorded with rc 6 ([#1038](https://github.com/suzworx/flywheel/issues/1038)) ([c0d49f5](https://github.com/suzworx/flywheel/commit/c0d49f5bf16b8ec4165b2ef4a95adc6d24523b76)), refs [#1036](https://github.com/suzworx/flywheel/issues/1036)


### Documentation

* refresh the screenshots and demos for shell, browser and desktop ([#1034](https://github.com/suzworx/flywheel/issues/1034)) ([d13e2b0](https://github.com/suzworx/flywheel/commit/d13e2b0f656457eb071cb0386b157f67e71f7779))

## [0.88.0](https://github.com/suzworx/flywheel/compare/v0.87.0...v0.88.0) (2026-12-16)


### Features

* plan and dispatch warn when another in-flight unit looks like the same work ([#1030](https://github.com/suzworx/flywheel/issues/1030)) ([468f4bc](https://github.com/suzworx/flywheel/commit/468f4bc8b6f43c8e84e7e236ba78a48692f1a77b))


### Bug Fixes

* land --merge exits 0 when only the worktree cleanup fails ([#1032](https://github.com/suzworx/flywheel/issues/1032)) ([9325bc2](https://github.com/suzworx/flywheel/commit/9325bc256195c5612ec6134ab771202ae685d321))
* log --kind planned warns about an existing fw/&lt;id&gt; only when it holds foreign work ([#1029](https://github.com/suzworx/flywheel/issues/1029)) ([8a23143](https://github.com/suzworx/flywheel/commit/8a23143c4e2a36a1e35d0014abfade4ff06cb8a9))

## [0.87.0](https://github.com/suzworx/flywheel/compare/v0.86.0...v0.87.0) (2026-12-14)


### Features

* a factory-view row per workshop with its items, units, skips and escapes ([#993](https://github.com/suzworx/flywheel/issues/993)) ([21d568f](https://github.com/suzworx/flywheel/commit/21d568fc493d8b956c3f902da09ec962992d9c0e))
* a goal's per-workshop wall time against budget, from the ledger ([#999](https://github.com/suzworx/flywheel/issues/999)) ([3384a26](https://github.com/suzworx/flywheel/commit/3384a26dcc9d67b1a2bfc72b0cd027621652fc00))
* a sibling worktree on fw/&lt;task&gt; uses the main checkout's ledger without --dir ([#1025](https://github.com/suzworx/flywheel/issues/1025)) ([b57093f](https://github.com/suzworx/flywheel/commit/b57093f344a33354549ab07994b0c1e2f937daf1))
* a unit planned with built-by: lead is validated, inspected and landed without --exception ([#1027](https://github.com/suzworx/flywheel/issues/1027)) ([90eb3f8](https://github.com/suzworx/flywheel/commit/90eb3f804fdf3a8971832a231fcd948f20941531))
* a workshops section in config.json and a checked workshop: brief header ([#973](https://github.com/suzworx/flywheel/issues/973)) ([dfae898](https://github.com/suzworx/flywheel/commit/dfae898b8f1c2f940566c1f0084c881c7fd42c9b))
* attest and land --pr accept lead edits claimed before the merge ([#1003](https://github.com/suzworx/flywheel/issues/1003)) ([cfe608a](https://github.com/suzworx/flywheel/commit/cfe608a4f2b11646189cc2b5278ec1749347579e))
* bare flywheel verify checks the units landed or inspected since the last release ([#1026](https://github.com/suzworx/flywheel/issues/1026)) ([78c4f08](https://github.com/suzworx/flywheel/commit/78c4f089cba4cdb6f2705f59fb1993c14681a057))
* config maps factory roles to workers and names the expensive models ([#969](https://github.com/suzworx/flywheel/issues/969)) ([9bac71a](https://github.com/suzworx/flywheel/commit/9bac71a9535631821043229d463b19f96bc3798f))
* deliver a goal: PR, CI of the configured workflow, merge, deploy, smoke, verify ([#977](https://github.com/suzworx/flywheel/issues/977)) ([1356ca2](https://github.com/suzworx/flywheel/commit/1356ca230a6722a0ab4819e31f54ddc58ef10a7a))
* flywheel browser drives a headless browser, each step a ledger event ([#983](https://github.com/suzworx/flywheel/issues/983)) ([f9ba5c4](https://github.com/suzworx/flywheel/commit/f9ba5c484566df5b3e750dfb54ead691f36c395b))
* flywheel browser-host bridges lent tabs through a mailbox, with install for Chrome and Edge ([#1000](https://github.com/suzworx/flywheel/issues/1000)) ([4a91a19](https://github.com/suzworx/flywheel/commit/4a91a196bb23a18910083d8d3dc18ffed19cebce))
* flywheel clock prints a goal's workshop times and signals overruns ([#1008](https://github.com/suzworx/flywheel/issues/1008)) ([b6c4de8](https://github.com/suzworx/flywheel/commit/b6c4de88e9bf60a3d5dc519a63da43b3572bcc39))
* flywheel deliver &lt;goal&gt; takes a goal from its branch to a verified deployed build ([#992](https://github.com/suzworx/flywheel/issues/992)) ([ad3c8eb](https://github.com/suzworx/flywheel/commit/ad3c8ebef2e313329dded9126a62f59860f3e988))
* flywheel desktop lists, focuses, clicks, types and screenshots, each a ledger event ([#997](https://github.com/suzworx/flywheel/issues/997)) ([fa7f200](https://github.com/suzworx/flywheel/commit/fa7f200295eaf9b4ad1bcdce89faa4769ba30096))
* flywheel doctor warns about Tool room drift ([#1013](https://github.com/suzworx/flywheel/issues/1013)) ([090d509](https://github.com/suzworx/flywheel/commit/090d50983396f04778cc296c34103d2dce33b0d3))
* flywheel help prints each subcommand's flags ([#1018](https://github.com/suzworx/flywheel/issues/1018)) ([f3cbc57](https://github.com/suzworx/flywheel/commit/f3cbc57ea00017f5d2a02dab08b3ee9b21cb0303))
* flywheel init --factory sets the factory up ([#996](https://github.com/suzworx/flywheel/issues/996)) ([e7b07ae](https://github.com/suzworx/flywheel/commit/e7b07ae3f3690609296e7fc191ccd43a14b1e30f))
* flywheel lint accepts several briefs ([#981](https://github.com/suzworx/flywheel/issues/981)) ([5008287](https://github.com/suzworx/flywheel/commit/50082873528d68130a5175b18e3e0bc695ba8382))
* flywheel lint refuses a build or test unit staffed by an expensive model ([#986](https://github.com/suzworx/flywheel/issues/986)) ([65411ad](https://github.com/suzworx/flywheel/commit/65411ad73d363349c77ee16d2a5e5cdb592b67c8))
* flywheel rebase works in a sibling worktree on fw/&lt;task&gt; ([#1015](https://github.com/suzworx/flywheel/issues/1015)) ([b18658f](https://github.com/suzworx/flywheel/commit/b18658f7ca1a1667626a7f06220fb8d4be21d61b))
* flywheel retro improve, outcome and improvements ([#1012](https://github.com/suzworx/flywheel/issues/1012)) ([9148f09](https://github.com/suzworx/flywheel/commit/9148f091ac64603d4a1969ae7cbc414883267c5a))
* flywheel shell reads the ledger into its panes ([#974](https://github.com/suzworx/flywheel/issues/974)) ([5459ef3](https://github.com/suzworx/flywheel/commit/5459ef3e8dfc654923f82d0c9a11b1144c28885f))
* flywheel shell, one terminal workspace for the factory ([#988](https://github.com/suzworx/flywheel/issues/988)) ([a6dcfbf](https://github.com/suzworx/flywheel/commit/a6dcfbf07b1ed6a10434fe87708778e586418282))
* flywheel toolroom approve records the reviewer's verdict on a vetted tree hash ([#982](https://github.com/suzworx/flywheel/issues/982)) ([93f302c](https://github.com/suzworx/flywheel/commit/93f302c98ec02bfd9cd25ac4a0140e3e3bd1acf3))
* flywheel toolroom gaps lists missing tools per workshop; discover prints searches ([#1006](https://github.com/suzworx/flywheel/issues/1006)) ([9711adf](https://github.com/suzworx/flywheel/commit/9711adfda6dea17136600132ee1d986b5668e42b))
* flywheel toolroom install copies an approved tree, pinned by its hash ([#989](https://github.com/suzworx/flywheel/issues/989)) ([2b04d9a](https://github.com/suzworx/flywheel/commit/2b04d9a2bc736c55445de1f930b796d51c9ef553))
* flywheel toolroom scaffold writes skill, agent and brief skeletons from the profile ([#991](https://github.com/suzworx/flywheel/issues/991)) ([ebf3816](https://github.com/suzworx/flywheel/commit/ebf3816da907271bb56932bdf3710483a2087141))
* flywheel toolroom status lists Tool room items and their drift ([#995](https://github.com/suzworx/flywheel/issues/995)) ([9b3f597](https://github.com/suzworx/flywheel/commit/9b3f5976799c526ffc027f6f19a969c1570bc961))
* flywheel toolroom vet lists and flags a skill or tool tree before install ([#966](https://github.com/suzworx/flywheel/issues/966)) ([9876db7](https://github.com/suzworx/flywheel/commit/9876db79401639b638b7c756bfa835cd0ceb15dd))
* flywheel tour runs the design gauge tour headless and records its counts ([#998](https://github.com/suzworx/flywheel/issues/998)) ([cabe14c](https://github.com/suzworx/flywheel/commit/cabe14cd76539520a5bb1d24f859fd3d65a269eb))
* gate profiles per unit kind in flywheel lint ([#984](https://github.com/suzworx/flywheel/issues/984)) ([58b250d](https://github.com/suzworx/flywheel/commit/58b250db116c67fdfa0c9025219da8b2050c7039))
* init --factory scaffolds workshop agents and context packs, measures budgets, writes a retro baseline ([#1011](https://github.com/suzworx/flywheel/issues/1011)) ([040a768](https://github.com/suzworx/flywheel/commit/040a7681454f442882ce850d11a0a6fd6effa160))
* inspect says when only a rebase made its readings stale ([#1019](https://github.com/suzworx/flywheel/issues/1019)) ([fc0814c](https://github.com/suzworx/flywheel/commit/fc0814c9071fbb0f55268d70b1f574e0303802d4))
* internal/browser drives Chrome and Edge over a CDP pipe ([#968](https://github.com/suzworx/flywheel/issues/968)) ([f1a5cf7](https://github.com/suzworx/flywheel/commit/f1a5cf72f35774ed9ce731784808e376d8711c4a))
* internal/desktop drives the Windows desktop through user32 and gdi32 ([#972](https://github.com/suzworx/flywheel/issues/972)) ([e8be23e](https://github.com/suzworx/flywheel/commit/e8be23e3cff160d8bc59d671b19c1098ed033004))
* land --commit --session records the landing's session ([#979](https://github.com/suzworx/flywheel/issues/979)) ([9df167d](https://github.com/suzworx/flywheel/commit/9df167d868423fddb433a247e3f86d377966c8d9))
* land --merge reuses the inspected reading when the tree is unchanged ([#1005](https://github.com/suzworx/flywheel/issues/1005)) ([74b0c69](https://github.com/suzworx/flywheel/commit/74b0c6991f1275f8b09f8928a812056d01753867))
* land --pr names the unit by its fw/&lt;task&gt; head branch ([#980](https://github.com/suzworx/flywheel/issues/980)) ([870f514](https://github.com/suzworx/flywheel/commit/870f514bb3951d2340be15bc5e79aee59c5a3097))
* lint --base REF resolves owns against a stacked unit's base ([#1010](https://github.com/suzworx/flywheel/issues/1010)) ([68a6155](https://github.com/suzworx/flywheel/commit/68a6155c2033a9d28ededc6e95c1c2616b11c313))
* lint --probe --workdir probes gates in a unit's tree ([#1004](https://github.com/suzworx/flywheel/issues/1004)) ([314b462](https://github.com/suzworx/flywheel/commit/314b46203c60ff82c013049004bf8778627936b7))
* macOS and Linux X11 desktop backends ([#985](https://github.com/suzworx/flywheel/issues/985)) ([cd0a330](https://github.com/suzworx/flywheel/commit/cd0a3309f11aae73920be256f2f6a6be45e7e19d))
* retro improvements as ledger events ([#994](https://github.com/suzworx/flywheel/issues/994)) ([e405682](https://github.com/suzworx/flywheel/commit/e405682c79fb3ec659edf26ca359bf679ab11239))
* the flywheel bridge extension lends one tab at a time to flywheel browser --lent ([#1020](https://github.com/suzworx/flywheel/issues/1020)) ([cb74c75](https://github.com/suzworx/flywheel/commit/cb74c755ac26c2b1c9523b6f2b8f4cd63c07224f))
* the layout engine of flywheel shell (panes, breakpoints, golden frames) ([#970](https://github.com/suzworx/flywheel/issues/970)) ([77f86d1](https://github.com/suzworx/flywheel/commit/77f86d15fd81782bba58d903eb247007665a92b6))
* the owns-collision refusal names the holder's worktree and suggests needs: ([#1017](https://github.com/suzworx/flywheel/issues/1017)) ([f1804ab](https://github.com/suzworx/flywheel/commit/f1804ab15ad0267c1e7199559999f4f1c9eccc38))
* toolroom approve refuses a reviewer who vetted the tree (R2) ([#1014](https://github.com/suzworx/flywheel/issues/1014)) ([8f3d017](https://github.com/suzworx/flywheel/commit/8f3d01790eeeb4994cb76b385fee5e9a9fc8858c))
* transferred, skipped and escape events, recordable with flywheel log ([#987](https://github.com/suzworx/flywheel/issues/987)) ([4595d66](https://github.com/suzworx/flywheel/commit/4595d6687098d73da030bfc2add2c0aafdbaab9f))
* warn at dispatch and in doctor when integration.branch is stale ([#976](https://github.com/suzworx/flywheel/issues/976)) ([bb770ab](https://github.com/suzworx/flywheel/commit/bb770abc3693532f287eff0befe546936e2a9698))


### Bug Fixes

* claim-edit can claim a lead edit in a --workdir unit's own tree ([#1001](https://github.com/suzworx/flywheel/issues/1001)) ([a2a3de0](https://github.com/suzworx/flywheel/commit/a2a3de02e142e1ea7b44b852de4ddc5a07fb07ab))
* cmd/flywheel tests pass when run inside a task worktree ([#978](https://github.com/suzworx/flywheel/issues/978)) ([771dc78](https://github.com/suzworx/flywheel/commit/771dc789aa68febb5ec7c2f53e8e39754c446018))
* commands run in a sibling fw/&lt;task&gt; worktree use the main ledger ([#1021](https://github.com/suzworx/flywheel/issues/1021)) ([e7af528](https://github.com/suzworx/flywheel/commit/e7af5286adc3bf0c95359b0be8f59ec5169448ef))
* inspect and verify refuse a relaxed pass when the tree's latest owns reading found paths outside owns ([#1016](https://github.com/suzworx/flywheel/issues/1016)) ([064e728](https://github.com/suzworx/flywheel/commit/064e728c669d1d6986f0bb6a4042998f7380bbc2))
* land --merge's owns check diffs against the base it rebased onto ([#975](https://github.com/suzworx/flywheel/issues/975)) ([33608bc](https://github.com/suzworx/flywheel/commit/33608bc414adae71fe745dbe2bd9b1a8b672ddac))
* land --pr skips units that landed before the PR ([#1009](https://github.com/suzworx/flywheel/issues/1009)) ([1001e2f](https://github.com/suzworx/flywheel/commit/1001e2f0a30cdb9198ee5fedb7e7a28afcb52283))
* lint's end-to-end warning ignores go test name filters ([#1002](https://github.com/suzworx/flywheel/issues/1002)) ([26827d3](https://github.com/suzworx/flywheel/commit/26827d33fdb5419bac92f6057f5ceb8d05d8726c))
* the owns check attributes a --workdir sibling's edits to the unit dispatched there ([#990](https://github.com/suzworx/flywheel/issues/990)) ([40456f4](https://github.com/suzworx/flywheel/commit/40456f45c090cb0d3e0b45bed14f87535608589e))
* validate recognises sibling worktrees on fw/&lt;task&gt; as task worktrees ([#1007](https://github.com/suzworx/flywheel/issues/1007)) ([71d91dc](https://github.com/suzworx/flywheel/commit/71d91dc842d0b14b46ce71a796590304c542560a))


### Documentation

* features.md model policy, worker-brief.md header keys. F6 ([#960](https://github.com/suzworx/flywheel/issues/960)). ([65411ad](https://github.com/suzworx/flywheel/commit/65411ad73d363349c77ee16d2a5e5cdb592b67c8))
* workshop and Tool room designs, and the flywheel-designer skill ([#967](https://github.com/suzworx/flywheel/issues/967)) ([79aed17](https://github.com/suzworx/flywheel/commit/79aed17b8ed5996147cb01de1c6b8ef2435e9d7d))


### Refactoring

* inspect and verify share one T3 readings predicate ([#1023](https://github.com/suzworx/flywheel/issues/1023)) ([256924f](https://github.com/suzworx/flywheel/commit/256924fdba8b59d565116c6521ff93a938d3cae3))

## [0.86.0](https://github.com/suzworx/flywheel/compare/v0.85.0...v0.86.0) (2026-12-13)


### Features

* flywheel toolroom profile detects task runners and package managers ([#963](https://github.com/suzworx/flywheel/issues/963)) ([295c55f](https://github.com/suzworx/flywheel/commit/295c55ff26ee2a1a8355bbeb324df61b3d474033))

## [0.85.0](https://github.com/suzworx/flywheel/compare/v0.84.8...v0.85.0) (2026-12-13)


### Features

* a claude worker's variant sets claude --effort ([#959](https://github.com/suzworx/flywheel/issues/959)) ([77c214c](https://github.com/suzworx/flywheel/commit/77c214cf4f700582109a8d35c9a0114e73f1f968))
* flywheel toolroom profile detects the project's stack ([#962](https://github.com/suzworx/flywheel/issues/962)) ([ecfa383](https://github.com/suzworx/flywheel/commit/ecfa38350526b3fab6e434246011968b5ad0389f))

## [0.84.8](https://github.com/suzworx/flywheel/compare/v0.84.7...v0.84.8) (2026-11-14)


### Bug Fixes

* config get/set read and change a worker's allowed_tools and disallowed_tools ([#957](https://github.com/suzworx/flywheel/issues/957)) ([574d0b7](https://github.com/suzworx/flywheel/commit/574d0b7a0d3b8d2bd347582919c920a9e879f771)), closes [#956](https://github.com/suzworx/flywheel/issues/956)

## [0.84.7](https://github.com/suzworx/flywheel/compare/v0.84.6...v0.84.7) (2026-11-07)


### Bug Fixes

* a resume or correction without --worker stays on the worker that ran the last attempt ([#954](https://github.com/suzworx/flywheel/issues/954)) ([8029af0](https://github.com/suzworx/flywheel/commit/8029af01b935791de0c44a9776f6f36b6dba6283))

## [0.84.6](https://github.com/suzworx/flywheel/compare/v0.84.5...v0.84.6) (2026-10-30)


### Bug Fixes

* worker_policy.deny accepts a colon inside an entry, so a colon-named script can be denied ([#952](https://github.com/suzworx/flywheel/issues/952)) ([6db4333](https://github.com/suzworx/flywheel/commit/6db433386024d787b3fdf53ecb897de6bae0b04b)), closes [#951](https://github.com/suzworx/flywheel/issues/951)

## [0.84.5](https://github.com/suzworx/flywheel/compare/v0.84.4...v0.84.5) (2026-10-30)


### Bug Fixes

* a clean stop names the gates the worker did not rerun after its last write ([#949](https://github.com/suzworx/flywheel/issues/949)) ([67ce4ab](https://github.com/suzworx/flywheel/commit/67ce4ab9efb220f31bb1f5dc30627808f3007464)), closes [#948](https://github.com/suzworx/flywheel/issues/948)

## [0.84.4](https://github.com/suzworx/flywheel/compare/v0.84.3...v0.84.4) (2026-10-30)


### Bug Fixes

* validate skips flywheel's own generated files in its upstream readings ([#946](https://github.com/suzworx/flywheel/issues/946)) ([b5e4b8f](https://github.com/suzworx/flywheel/commit/b5e4b8fec5dfbfa575afc2a3e6eeb13a39311297)), closes [#945](https://github.com/suzworx/flywheel/issues/945)

## [0.84.3](https://github.com/suzworx/flywheel/compare/v0.84.2...v0.84.3) (2026-10-30)


### Bug Fixes

* the dropped-upstream check reads the diff under any repository config ([#944](https://github.com/suzworx/flywheel/issues/944)) ([cdaa27c](https://github.com/suzworx/flywheel/commit/cdaa27c9a9f3381ecfeadae014cebf40cfcc7dab)), closes [#941](https://github.com/suzworx/flywheel/issues/941)
* validate reports when a unit removes lines an earlier fix added ([#942](https://github.com/suzworx/flywheel/issues/942)) ([cc50ee9](https://github.com/suzworx/flywheel/commit/cc50ee96d27983801318486f7fcbac354b09b79e)), closes [#940](https://github.com/suzworx/flywheel/issues/940)

## [0.84.2](https://github.com/suzworx/flywheel/compare/v0.84.1...v0.84.2) (2026-10-30)


### Bug Fixes

* validate attributes a landed unit's task-worktree content to that unit ([#938](https://github.com/suzworx/flywheel/issues/938)) ([f156928](https://github.com/suzworx/flywheel/commit/f156928fdd078a31a138237ede09c3dba1e035bf)), closes [#937](https://github.com/suzworx/flywheel/issues/937)

## [0.84.1](https://github.com/suzworx/flywheel/compare/v0.84.0...v0.84.1) (2026-10-30)


### Bug Fixes

* validate names the worktree commit remedy for paths left uncommitted ([#935](https://github.com/suzworx/flywheel/issues/935)) ([c3d5724](https://github.com/suzworx/flywheel/commit/c3d5724886aef544557f2e26f6c41c47ceb64c5c)), closes [#934](https://github.com/suzworx/flywheel/issues/934)

## [0.84.0](https://github.com/suzworx/flywheel/compare/v0.83.0...v0.84.0) (2026-10-29)


### Features

* doctor, fleet and init follow ledger.dir ([#931](https://github.com/suzworx/flywheel/issues/931)) ([cd017b5](https://github.com/suzworx/flywheel/commit/cd017b549c46059b956311619014ea381c8bd9d0)), closes [#464](https://github.com/suzworx/flywheel/issues/464)
* the CI audit and ledger backup follow ledger.dir ([#933](https://github.com/suzworx/flywheel/issues/933)) ([b1bdb39](https://github.com/suzworx/flywheel/commit/b1bdb3974ac9365b1c441c26806c9b118c95e1a2)), closes [#464](https://github.com/suzworx/flywheel/issues/464)

## [0.83.0](https://github.com/suzworx/flywheel/compare/v0.82.0...v0.83.0) (2026-10-29)


### Features

* config ledger.dir moves the event log outside the checkout ([#928](https://github.com/suzworx/flywheel/issues/928)) ([e092854](https://github.com/suzworx/flywheel/commit/e09285490a22fcde35b3c8418afa8e150c19f4fe)), closes [#464](https://github.com/suzworx/flywheel/issues/464)
* flywheel ledger move migrates the in-tree event log into ledger.dir ([#930](https://github.com/suzworx/flywheel/issues/930)) ([6782d7f](https://github.com/suzworx/flywheel/commit/6782d7f5a2f4a7b4b0c6ff9db0a1f7287d65e6c3)), closes [#464](https://github.com/suzworx/flywheel/issues/464)

## [0.82.0](https://github.com/suzworx/flywheel/compare/v0.81.0...v0.82.0) (2026-10-29)


### Features

* config attest.lead_paths names lead-maintained tracking files attest's T3 path check skips ([#927](https://github.com/suzworx/flywheel/issues/927)) ([8aca25e](https://github.com/suzworx/flywheel/commit/8aca25e859c5307e7e024bb80138c4c8810acf3a)), closes [#895](https://github.com/suzworx/flywheel/issues/895)
* flywheel run seeds an owned stage: staging file from its existing protected destination at dispatch ([#925](https://github.com/suzworx/flywheel/issues/925)) ([a330994](https://github.com/suzworx/flywheel/commit/a330994a0c609c76fe6a57aca3f35df8d5a92360)), closes [#898](https://github.com/suzworx/flywheel/issues/898)

## [0.81.0](https://github.com/suzworx/flywheel/compare/v0.80.3...v0.81.0) (2026-10-29)


### Features

* flywheel attest --scope tasks:a,b attests one unit of a trailer-less multi-unit squash ([#924](https://github.com/suzworx/flywheel/issues/924)) ([e9b989e](https://github.com/suzworx/flywheel/commit/e9b989ec4b80106af1deb4fe3a354cb2da75d2bd)), closes [#908](https://github.com/suzworx/flywheel/issues/908)


### Bug Fixes

* validate attributes another ledger's task worktree to that ledger's in-flight task ([#922](https://github.com/suzworx/flywheel/issues/922)) ([89e5ba3](https://github.com/suzworx/flywheel/commit/89e5ba3568fa98097923200695d7cc521fb54710)), closes [#918](https://github.com/suzworx/flywheel/issues/918)

## [0.80.3](https://github.com/suzworx/flywheel/compare/v0.80.2...v0.80.3) (2026-10-29)


### Bug Fixes

* one tool call open past tool_stall_timeout stalls the run, though its heartbeats keep the run file growing ([#919](https://github.com/suzworx/flywheel/issues/919)) ([2094871](https://github.com/suzworx/flywheel/commit/2094871013690890ad8b075e3194a5dca803408b)), closes [#917](https://github.com/suzworx/flywheel/issues/917)
* the claude deny list stops refusing read-only git stash list/show and git worktree list ([#921](https://github.com/suzworx/flywheel/issues/921)) ([ab760ea](https://github.com/suzworx/flywheel/commit/ab760ea0c3b7e4ba89b776b5b959df39b864d2ed)), closes [#916](https://github.com/suzworx/flywheel/issues/916)

## [0.80.2](https://github.com/suzworx/flywheel/compare/v0.80.1...v0.80.2) (2026-10-29)


### Bug Fixes

* a correction keeps the owns every earlier correction delta widened, until the next fresh attempt ([#913](https://github.com/suzworx/flywheel/issues/913)) ([259565e](https://github.com/suzworx/flywheel/commit/259565e2c76d6404d4aa8b44110b9aad7765dfe2)), closes [#912](https://github.com/suzworx/flywheel/issues/912)
* plain flywheel lint warns on a kind: fix brief that run refuses it until a red base probe is recorded ([#915](https://github.com/suzworx/flywheel/issues/915)) ([0aa5e7b](https://github.com/suzworx/flywheel/commit/0aa5e7b221bf0984a1b8ba09f078bf9321ab7095)), closes [#896](https://github.com/suzworx/flywheel/issues/896)

## [0.80.1](https://github.com/suzworx/flywheel/compare/v0.80.0...v0.80.1) (2026-10-29)


### Bug Fixes

* a claude worker's write to its own session scratchpad is not off-course ([#909](https://github.com/suzworx/flywheel/issues/909)) ([21561b4](https://github.com/suzworx/flywheel/commit/21561b4624c9c03f1faa9969cbc663d8d39d8673)), closes [#906](https://github.com/suzworx/flywheel/issues/906)
* landedTree returns git's error; attest and inspect say 'not in the repository' only for a commit that does not resolve ([#911](https://github.com/suzworx/flywheel/issues/911)) ([9645577](https://github.com/suzworx/flywheel/commit/96455774916b2ebcfd5885c70d4a0f763c268640)), closes [#907](https://github.com/suzworx/flywheel/issues/907)

## [0.80.0](https://github.com/suzworx/flywheel/compare/v0.79.3...v0.80.0) (2026-10-29)


### Features

* flywheel worktree commit re-runs the attempt commit against amended owns ([#904](https://github.com/suzworx/flywheel/issues/904)) ([582ce41](https://github.com/suzworx/flywheel/commit/582ce4126d56ccd29012e56bfe11b1be53b6d8d7)), closes [#897](https://github.com/suzworx/flywheel/issues/897)


### Bug Fixes

* landedTree forces the ledger out of its temp index, so attest and inspect --commit resolve a commit when the checkout's ledger is dirty ([#902](https://github.com/suzworx/flywheel/issues/902)) ([d23ea71](https://github.com/suzworx/flywheel/commit/d23ea71fa72d3dd5ae7886d267465780f8c1b7f4))

## [0.79.3](https://github.com/suzworx/flywheel/compare/v0.79.2...v0.79.3) (2026-10-29)


### Bug Fixes

* a --resume/--delta that continues in the task worktree runs as --worktree, so its attempt is committed ([#899](https://github.com/suzworx/flywheel/issues/899)) ([9498fda](https://github.com/suzworx/flywheel/commit/9498fdade3a40b372af1465556e7c68048f42b4a)), closes [#894](https://github.com/suzworx/flywheel/issues/894)
* the dispatch lock never covers worktree creation or worktree.setup ([#901](https://github.com/suzworx/flywheel/issues/901)) ([5cd2c88](https://github.com/suzworx/flywheel/commit/5cd2c888bd58171397a48e55b5c3573066a5d258)), closes [#893](https://github.com/suzworx/flywheel/issues/893)

## [0.79.2](https://github.com/suzworx/flywheel/compare/v0.79.1...v0.79.2) (2026-10-29)


### Bug Fixes

* the red-first refusal says what to gate when the worker writes the regression test ([#891](https://github.com/suzworx/flywheel/issues/891)) ([f46bb25](https://github.com/suzworx/flywheel/commit/f46bb25b16b0da6f2d9dca82e8629babbeeb7b01)), closes [#889](https://github.com/suzworx/flywheel/issues/889)

## [0.79.1](https://github.com/suzworx/flywheel/compare/v0.79.0...v0.79.1) (2026-10-28)


### Bug Fixes

* a claude worker can read through its needs-state (link) paths ([#887](https://github.com/suzworx/flywheel/issues/887)) ([a0162e6](https://github.com/suzworx/flywheel/commit/a0162e67aaf90464be818a443e49258c58345c4f)), closes [#886](https://github.com/suzworx/flywheel/issues/886)

## [0.79.0](https://github.com/suzworx/flywheel/compare/v0.78.6...v0.79.0) (2026-10-28)


### Features

* land --exception on a PR merge commit prints a hint naming land --pr ([#884](https://github.com/suzworx/flywheel/issues/884)) ([2e5ffb0](https://github.com/suzworx/flywheel/commit/2e5ffb0dbda2706a430c6fda6d27ed91ff9bb84f)), closes [#883](https://github.com/suzworx/flywheel/issues/883)

## [0.78.6](https://github.com/suzworx/flywheel/compare/v0.78.5...v0.78.6) (2026-10-28)


### Bug Fixes

* a worker's temp directory is outside any git repository ([#881](https://github.com/suzworx/flywheel/issues/881)) ([5c01f5e](https://github.com/suzworx/flywheel/commit/5c01f5edb2b0f8c6c15983bd33477e3dd44e7e0f)), closes [#880](https://github.com/suzworx/flywheel/issues/880)

## [0.78.5](https://github.com/suzworx/flywheel/compare/v0.78.4...v0.78.5) (2026-10-28)


### Bug Fixes

* a config key at the wrong level says where it belongs ([#874](https://github.com/suzworx/flywheel/issues/874)) ([5c48354](https://github.com/suzworx/flywheel/commit/5c483544e83100f71848a5700c7912f588efe12b)), closes [#873](https://github.com/suzworx/flywheel/issues/873)
* each worker attempt gets a scratch directory in its own tree ([#877](https://github.com/suzworx/flywheel/issues/877)) ([89fd7d5](https://github.com/suzworx/flywheel/commit/89fd7d56a89a9bc02022e45b7e0e563293001996)), closes [#872](https://github.com/suzworx/flywheel/issues/872)
* inspect --commit's T3 refusal names flywheel attest ([#875](https://github.com/suzworx/flywheel/issues/875)) ([36263a4](https://github.com/suzworx/flywheel/commit/36263a4323b589ad4d08f513a0b9cbca495be534)), closes [#871](https://github.com/suzworx/flywheel/issues/871)

## [0.78.4](https://github.com/suzworx/flywheel/compare/v0.78.3...v0.78.4) (2026-10-28)


### Bug Fixes

* config validate knows the claude model claude-haiku-5-5 ([#869](https://github.com/suzworx/flywheel/issues/869)) ([e97745e](https://github.com/suzworx/flywheel/commit/e97745efef6c9a9a395dcaa1e3f2c4a305f153ed)), closes [#868](https://github.com/suzworx/flywheel/issues/868)

## [0.78.3](https://github.com/suzworx/flywheel/compare/v0.78.2...v0.78.3) (2026-10-28)


### Bug Fixes

* a gate run late in a long chained shell command counts as run ([#866](https://github.com/suzworx/flywheel/issues/866)) ([d7d2967](https://github.com/suzworx/flywheel/commit/d7d29676d752a776692a22f699c8c97b280c863e)), closes [#865](https://github.com/suzworx/flywheel/issues/865)

## [0.78.2](https://github.com/suzworx/flywheel/compare/v0.78.1...v0.78.2) (2026-10-27)


### Bug Fixes

* the factory andon drops run-state entries of units the lead already ruled on or that left the line ([#862](https://github.com/suzworx/flywheel/issues/862)) ([450fa7a](https://github.com/suzworx/flywheel/commit/450fa7ac06a8c51b716639e6a52b08b21acd33d1)), closes [#860](https://github.com/suzworx/flywheel/issues/860)
* verify --shipped refuses a unit that was never judged, and the pre-push hook runs it ([#864](https://github.com/suzworx/flywheel/issues/864)) ([a8ffb87](https://github.com/suzworx/flywheel/commit/a8ffb87447196d633d2e21d999330ea745f7bae0)), closes [#861](https://github.com/suzworx/flywheel/issues/861)

## [0.78.1](https://github.com/suzworx/flywheel/compare/v0.78.0...v0.78.1) (2026-10-17)


### Bug Fixes

* validate ends with a verdict line, and lint warns on a gate whose ';' discards an earlier command's exit status ([#858](https://github.com/suzworx/flywheel/issues/858)) ([f6c7f06](https://github.com/suzworx/flywheel/commit/f6c7f06936a4c4a720b013c3372289c66ab402f5)), closes [#857](https://github.com/suzworx/flywheel/issues/857)

## [0.78.0](https://github.com/suzworx/flywheel/compare/v0.77.0...v0.78.0) (2026-10-16)


### Features

* flywheel retro records a retrospective on a landed unit; lint.retro_required_since requires one before the next dispatch ([#855](https://github.com/suzworx/flywheel/issues/855)) ([0c611f8](https://github.com/suzworx/flywheel/commit/0c611f880f63199757e91aa3cb715f2e60de54c1)), closes [#854](https://github.com/suzworx/flywheel/issues/854)

## [0.77.0](https://github.com/suzworx/flywheel/compare/v0.76.0...v0.77.0) (2026-10-16)


### Features

* flywheel worktree remove refuses to discard a dirty worktree unless --discard records it ([#852](https://github.com/suzworx/flywheel/issues/852)) ([cbfb474](https://github.com/suzworx/flywheel/commit/cbfb47436ea443ae8290c55dabf5658487e80720)), closes [#851](https://github.com/suzworx/flywheel/issues/851)

## [0.76.0](https://github.com/suzworx/flywheel/compare/v0.75.0...v0.76.0) (2026-10-16)


### Features

* lint.required_observes requires a person's observe: check per owns path ([#849](https://github.com/suzworx/flywheel/issues/849)) ([ed23ee7](https://github.com/suzworx/flywheel/commit/ed23ee7410cd3c6f0129f00643beb75b8743efe5)), closes [#848](https://github.com/suzworx/flywheel/issues/848)

## [0.75.0](https://github.com/suzworx/flywheel/compare/v0.74.0...v0.75.0) (2026-10-16)


### Features

* lint.required_live_gates requires device-measured live-gates per owns path ([#846](https://github.com/suzworx/flywheel/issues/846)) ([ae301cb](https://github.com/suzworx/flywheel/commit/ae301cb04ae104cb1c02ef6a81149aa672f431e0)), closes [#845](https://github.com/suzworx/flywheel/issues/845)

## [0.74.0](https://github.com/suzworx/flywheel/compare/v0.73.0...v0.74.0) (2026-10-16)


### Features

* observe: checks only a person can make, required before pass (flywheel observe) ([#843](https://github.com/suzworx/flywheel/issues/843)) ([30c852d](https://github.com/suzworx/flywheel/commit/30c852d5908fdb6bda2999e86296bf9f018f84b0)), closes [#842](https://github.com/suzworx/flywheel/issues/842)

## [0.73.0](https://github.com/suzworx/flywheel/compare/v0.72.0...v0.73.0) (2026-10-08)


### Features

* land --pr lands every unit of a merged, CI-green PR on its merge commit ([#840](https://github.com/suzworx/flywheel/issues/840)) ([8b9d83c](https://github.com/suzworx/flywheel/commit/8b9d83c0a5fa7cfdf6effa02a86a1845b0bc93eb)), closes [#831](https://github.com/suzworx/flywheel/issues/831)

## [0.72.0](https://github.com/suzworx/flywheel/compare/v0.71.4...v0.72.0) (2026-10-08)


### Features

* retry a provider-error finish once, wait --notify, and name the resume path for rate-limited units ([#838](https://github.com/suzworx/flywheel/issues/838)) ([174e7cf](https://github.com/suzworx/flywheel/commit/174e7cf8de8b81ccaeb7f350c0bfe0b71415591d)), closes [#830](https://github.com/suzworx/flywheel/issues/830)

## [0.71.4](https://github.com/suzworx/flywheel/compare/v0.71.3...v0.71.4) (2026-10-08)


### Bug Fixes

* claude adapter allows the Skill tool when the brief names skills; worker rules name the stash alternative ([#834](https://github.com/suzworx/flywheel/issues/834)) ([b43737c](https://github.com/suzworx/flywheel/commit/b43737c7ec873431f4f1102466095efe11ba0d2f)), closes [#832](https://github.com/suzworx/flywheel/issues/832)
* red-first counts a base-tree probe recorded after dispatch but before the first finished attempt ([#837](https://github.com/suzworx/flywheel/issues/837)) ([1173ccb](https://github.com/suzworx/flywheel/commit/1173ccb7bd05c323b6efa7556ca5d6ab8996e197)), closes [#833](https://github.com/suzworx/flywheel/issues/833)
* validate re-checks worktree module resolution before any gate, and scans nested node_modules ([#835](https://github.com/suzworx/flywheel/issues/835)) ([bfa0dc0](https://github.com/suzworx/flywheel/commit/bfa0dc0a0edb61a81cb9546e7a825e57bc0211c9)), closes [#829](https://github.com/suzworx/flywheel/issues/829)

## [0.71.3](https://github.com/suzworx/flywheel/compare/v0.71.2...v0.71.3) (2026-10-07)


### Bug Fixes

* run refuses a correction delta that drops the red-probed gate of a kind: fix unit ([#826](https://github.com/suzworx/flywheel/issues/826)) ([a3414e7](https://github.com/suzworx/flywheel/commit/a3414e795e0e2aa3ad746d282b7299e17de6cd80)), closes [#825](https://github.com/suzworx/flywheel/issues/825)

## [0.71.2](https://github.com/suzworx/flywheel/compare/v0.71.1...v0.71.2) (2026-10-07)


### Bug Fixes

* worktree removal unlinks junctions and symlinks before git worktree remove ([#823](https://github.com/suzworx/flywheel/issues/823)) ([057d1df](https://github.com/suzworx/flywheel/commit/057d1df49787c1b4086b42d336c8f9fa9a1bb303)), closes [#822](https://github.com/suzworx/flywheel/issues/822)

## [0.71.1](https://github.com/suzworx/flywheel/compare/v0.71.0...v0.71.1) (2026-10-07)


### Bug Fixes

* run --worktree checks the worktree's own node_modules for links into the main checkout ([#820](https://github.com/suzworx/flywheel/issues/820)) ([f3b376e](https://github.com/suzworx/flywheel/commit/f3b376e8a74aee3160bc4f963bdee8e6c2efcfa3)), closes [#819](https://github.com/suzworx/flywheel/issues/819)

## [0.71.0](https://github.com/suzworx/flywheel/compare/v0.70.5...v0.71.0) (2026-10-07)


### Features

* gates.env_allow runs every gate with a clean, allow-listed environment ([#817](https://github.com/suzworx/flywheel/issues/817)) ([49c3060](https://github.com/suzworx/flywheel/commit/49c3060dc228dc6f751335b81ff83ebfe6c6394c)), closes [#809](https://github.com/suzworx/flywheel/issues/809)

## [0.70.5](https://github.com/suzworx/flywheel/compare/v0.70.4...v0.70.5) (2026-10-07)


### Bug Fixes

* lint --probe refuses a full-suite gate that fails on a CI-green base (rule host-dependent-gate) ([#815](https://github.com/suzworx/flywheel/issues/815)) ([5e0e508](https://github.com/suzworx/flywheel/commit/5e0e50872001548e50dd62e356b0bc4b6933c47c))

## [0.70.4](https://github.com/suzworx/flywheel/compare/v0.70.3...v0.70.4) (2026-10-07)


### Bug Fixes

* run refuses a kind: fix first dispatch with no red base probe (rule red-first) ([#813](https://github.com/suzworx/flywheel/issues/813)) ([122cee2](https://github.com/suzworx/flywheel/commit/122cee2e2a326fbe8da3e3126eabdf600a94aba2)), closes [#812](https://github.com/suzworx/flywheel/issues/812)

## [0.70.3](https://github.com/suzworx/flywheel/compare/v0.70.2...v0.70.3) (2026-10-07)


### Bug Fixes

* lint resolves the flywheel root when --dir is not given, so linting from a subdirectory works ([#810](https://github.com/suzworx/flywheel/issues/810)) ([4ed1fa2](https://github.com/suzworx/flywheel/commit/4ed1fa201e82f1e170eefed254ac6f29bf579cf2)), closes [#808](https://github.com/suzworx/flywheel/issues/808)

## [0.70.2](https://github.com/suzworx/flywheel/compare/v0.70.1...v0.70.2) (2026-10-07)


### Bug Fixes

* name the worker's tree in the lead message of every worktree or workdir dispatch ([#806](https://github.com/suzworx/flywheel/issues/806)) ([3dfb1a1](https://github.com/suzworx/flywheel/commit/3dfb1a1346a27cbc4e6602c4ea425900d4283185)), closes [#805](https://github.com/suzworx/flywheel/issues/805)

## [0.70.1](https://github.com/suzworx/flywheel/compare/v0.70.0...v0.70.1) (2026-10-07)


### Bug Fixes

* run --worktree warns when a nested worktree inherits the main checkout's node_modules ([#803](https://github.com/suzworx/flywheel/issues/803)) ([135c83d](https://github.com/suzworx/flywheel/commit/135c83d16358ea050269aae834b2baa361367156)), closes [#802](https://github.com/suzworx/flywheel/issues/802)

## [0.70.0](https://github.com/suzworx/flywheel/compare/v0.69.0...v0.70.0) (2026-10-06)


### Features

* factory, inspect and verify surface a vs-base gate pass ([#799](https://github.com/suzworx/flywheel/issues/799)) ([1bc6ab9](https://github.com/suzworx/flywheel/commit/1bc6ab91e45a9da9953e55dcf6a1b371b5713778)), closes [#788](https://github.com/suzworx/flywheel/issues/788)


### Bug Fixes

* gate[vs-base] on a lead-built unit compares against its planned base ([#801](https://github.com/suzworx/flywheel/issues/801)) ([0befec2](https://github.com/suzworx/flywheel/commit/0befec29f4ce504db3ff37bbf38dabcbba1f2850)), closes [#798](https://github.com/suzworx/flywheel/issues/798)

## [0.69.0](https://github.com/suzworx/flywheel/compare/v0.68.2...v0.69.0) (2026-10-06)


### Features

* gate[vs-base] passes a gate that fails the same way on the unit's base ([#796](https://github.com/suzworx/flywheel/issues/796)) ([140f8f2](https://github.com/suzworx/flywheel/commit/140f8f2848236db9596d8b557e2c5a5335efe296))

## [0.68.2](https://github.com/suzworx/flywheel/compare/v0.68.1...v0.68.2) (2026-10-06)


### Bug Fixes

* review --agent drops flywheel's own files from the unit's changed paths ([#794](https://github.com/suzworx/flywheel/issues/794)) ([eb5f768](https://github.com/suzworx/flywheel/commit/eb5f76828f82607f55a4e401d34d8d76bf09638e)), closes [#793](https://github.com/suzworx/flywheel/issues/793)

## [0.68.1](https://github.com/suzworx/flywheel/compare/v0.68.0...v0.68.1) (2026-10-06)


### Bug Fixes

* recover and next list the agent review a lead-built exception owes ([#792](https://github.com/suzworx/flywheel/issues/792)) ([d24c249](https://github.com/suzworx/flywheel/commit/d24c249483b89c127fba7d847da37c9fad0de3a2)), closes [#789](https://github.com/suzworx/flywheel/issues/789)
* review --agent refuses an empty diff and takes --base for a single task ([#790](https://github.com/suzworx/flywheel/issues/790)) ([245a667](https://github.com/suzworx/flywheel/commit/245a6671b54308247d6242278d504abe5f7a3415))

## [0.68.0](https://github.com/suzworx/flywheel/compare/v0.67.0...v0.68.0) (2026-10-04)


### Features

* lint.owns_companions makes a brief that owns a path also own the files that change with it ([#786](https://github.com/suzworx/flywheel/issues/786)) ([23e2713](https://github.com/suzworx/flywheel/commit/23e27134d98523022f417bebae1598d9fc51c7f3)), closes [#785](https://github.com/suzworx/flywheel/issues/785)

## [0.67.0](https://github.com/suzworx/flywheel/compare/v0.66.0...v0.67.0) (2026-10-02)


### Features

* brief stage: lines map a staging dir onto .claude/, and validate applies them before the gates ([#782](https://github.com/suzworx/flywheel/issues/782)) ([aff6f47](https://github.com/suzworx/flywheel/commit/aff6f47160a9a7a9df4f4e08ace8bf85fd2c1602))
* flywheel unstage removes a unit's staging copies once validate applied them, recorded and resumable ([#784](https://github.com/suzworx/flywheel/issues/784)) ([ba8989f](https://github.com/suzworx/flywheel/commit/ba8989f99d3229317ab0719eef714ae0d2a60024)), closes [#781](https://github.com/suzworx/flywheel/issues/781)

## [0.66.0](https://github.com/suzworx/flywheel/compare/v0.65.1...v0.66.0) (2026-10-02)


### Features

* inspect --group and land --group pass and land a group's members on one combined tree ([#780](https://github.com/suzworx/flywheel/issues/780)) ([5a6771e](https://github.com/suzworx/flywheel/commit/5a6771eb1ac9eb93d6ce3d63fb93d29052f9db13)), closes [#775](https://github.com/suzworx/flywheel/issues/775)
* ship records ci_failed, inspect refuses a pass until the brief gains a gate, stats count CI escapes ([#777](https://github.com/suzworx/flywheel/issues/777)) ([0c6dd81](https://github.com/suzworx/flywheel/commit/0c6dd812169fa9d722b7cd4f25b717c3e1a4beb4)), closes [#776](https://github.com/suzworx/flywheel/issues/776)
* validate --group runs a group's gates once on one combined tree and records a reading per member ([#779](https://github.com/suzworx/flywheel/issues/779)) ([14403ba](https://github.com/suzworx/flywheel/commit/14403ba5159744f3c56a39e235528dccf771c52a))

## [0.65.1](https://github.com/suzworx/flywheel/compare/v0.65.0...v0.65.1) (2026-10-02)


### Bug Fixes

* the claude model catalog knows claude-sonnet-5-5 ([#771](https://github.com/suzworx/flywheel/issues/771)) ([9ff319a](https://github.com/suzworx/flywheel/commit/9ff319ad3c9e565e93f773a840274f953dabcc42)), closes [#768](https://github.com/suzworx/flywheel/issues/768)
* validate fails a tree that dropped merged upstream lines, and warns on unmerged ones ([#774](https://github.com/suzworx/flywheel/issues/774)) ([eeea4ed](https://github.com/suzworx/flywheel/commit/eeea4ed4c26a5360c2497f3265e618eeaf3f5563)), closes [#770](https://github.com/suzworx/flywheel/issues/770)
* validate re-installs needs-state (install) paths when the lockfile moved ([#772](https://github.com/suzworx/flywheel/issues/772)) ([0a70557](https://github.com/suzworx/flywheel/commit/0a705576c4bb9436c1ef60e560501146534e949f)), closes [#769](https://github.com/suzworx/flywheel/issues/769)

## [0.65.0](https://github.com/suzworx/flywheel/compare/v0.64.0...v0.65.0) (2026-10-02)


### Features

* ship opens its PR as a draft and marks it ready only when CI passes ([#766](https://github.com/suzworx/flywheel/issues/766)) ([9b7879f](https://github.com/suzworx/flywheel/commit/9b7879f14be227483a0f8492fea45081f6bf1ad3)), closes [#765](https://github.com/suzworx/flywheel/issues/765)

## [0.64.0](https://github.com/suzworx/flywheel/compare/v0.63.1...v0.64.0) (2026-10-02)


### Features

* a brief names a claude agent: run passes it inline with --agents/--agent ([#764](https://github.com/suzworx/flywheel/issues/764)) ([beb0d09](https://github.com/suzworx/flywheel/commit/beb0d09a85b879010edc2865fef38f07b8df498d)), closes [#755](https://github.com/suzworx/flywheel/issues/755)


### Documentation

* shared-tree fan-out: several --workdir units in one worktree on disjoint owns ([#762](https://github.com/suzworx/flywheel/issues/762)) ([f93706f](https://github.com/suzworx/flywheel/commit/f93706f0c93295f451c961f607f070acb05bf825)), closes [#761](https://github.com/suzworx/flywheel/issues/761)

## [0.63.1](https://github.com/suzworx/flywheel/compare/v0.63.0...v0.63.1) (2026-10-02)


### Bug Fixes

* a worker that routes a denied write another way is caught: inspect refuses a changed path whose write was denied ([#760](https://github.com/suzworx/flywheel/issues/760)) ([e9e4795](https://github.com/suzworx/flywheel/commit/e9e47953c9ec246f778242a50843751136fd63a4)), closes [#757](https://github.com/suzworx/flywheel/issues/757)
* claude workers cannot write .mcp.json either: lint and run refuse owns on every path Claude Code protects ([#758](https://github.com/suzworx/flywheel/issues/758)) ([9e40907](https://github.com/suzworx/flywheel/commit/9e40907635ace8c8fea0c230721b57cfe70b8614)), closes [#756](https://github.com/suzworx/flywheel/issues/756)

## [0.63.0](https://github.com/suzworx/flywheel/compare/v0.62.0...v0.63.0) (2026-10-01)


### Features

* lint.required_gates: lint, run and validate refuse a brief missing a configured gate ([#753](https://github.com/suzworx/flywheel/issues/753)) ([3ad6a43](https://github.com/suzworx/flywheel/commit/3ad6a43ecd3e15943bf04558f65b3f79257ebb8a)), closes [#751](https://github.com/suzworx/flywheel/issues/751)


### Bug Fixes

* validate and inspect point to claim-edit when a path in the unit's own tree is outside owns ([#752](https://github.com/suzworx/flywheel/issues/752)) ([c76d4d0](https://github.com/suzworx/flywheel/commit/c76d4d0f8afa894c218c3b2649c2bc634193b3a0)), closes [#750](https://github.com/suzworx/flywheel/issues/750)

## [0.62.0](https://github.com/suzworx/flywheel/compare/v0.61.1...v0.62.0) (2026-10-01)


### Features

* a worker's models_allowed list: config validate and flywheel run refuse a model outside it ([#749](https://github.com/suzworx/flywheel/issues/749)) ([2103deb](https://github.com/suzworx/flywheel/commit/2103deb3e8029d333954cb955caa4ec33095e3ad)), closes [#746](https://github.com/suzworx/flywheel/issues/746)
* flywheel lint refuses a brief whose text names an existing path outside the checkout ([#747](https://github.com/suzworx/flywheel/issues/747)) ([4705fa7](https://github.com/suzworx/flywheel/commit/4705fa761a300a711052a224a6baed636c62686b)), closes [#746](https://github.com/suzworx/flywheel/issues/746)

## [0.61.1](https://github.com/suzworx/flywheel/compare/v0.61.0...v0.61.1) (2026-10-01)


### Documentation

* the screens page draws the v0.61 sort and filter keys ([#744](https://github.com/suzworx/flywheel/issues/744)) ([603d39b](https://github.com/suzworx/flywheel/commit/603d39ba0e7315060ab6f366e57541c25bfe9b87)), closes [#743](https://github.com/suzworx/flywheel/issues/743)

## [0.61.0](https://github.com/suzworx/flywheel/compare/v0.60.0...v0.61.0) (2026-10-01)


### Features

* flywheel factory filters by one column (/NAME=pattern) and sorts by a column cursor (&lt; &gt; ~) ([#742](https://github.com/suzworx/flywheel/issues/742)) ([4f56f20](https://github.com/suzworx/flywheel/commit/4f56f20b394427d1fc7763a437a44f6c78fb2dd1)), closes [#583](https://github.com/suzworx/flywheel/issues/583)


### Bug Fixes

* validate's unknown-kind error lists every kind from the kinds map ([#740](https://github.com/suzworx/flywheel/issues/740)) ([fe948a8](https://github.com/suzworx/flywheel/commit/fe948a8db54ae0c2f58914d2e4b448e4a3d4f4ff)), closes [#739](https://github.com/suzworx/flywheel/issues/739)

## [0.60.0](https://github.com/suzworx/flywheel/compare/v0.59.0...v0.60.0) (2026-10-01)


### Features

* the factory view shows a gate's live wait for a shared resource (resource_wait) ([#737](https://github.com/suzworx/flywheel/issues/737)) ([95f5412](https://github.com/suzworx/flywheel/commit/95f5412267f545da4317eba077c159282b75b539)), closes [#697](https://github.com/suzworx/flywheel/issues/697)

## [0.59.0](https://github.com/suzworx/flywheel/compare/v0.58.0...v0.59.0) (2026-10-01)


### Features

* validate holds exclusive per-repository locks for the shared resources a brief's resources: line names ([#735](https://github.com/suzworx/flywheel/issues/735)) ([f1bb9dc](https://github.com/suzworx/flywheel/commit/f1bb9dca4df234e5061c0ea87dc19db0fde302a1)), closes [#697](https://github.com/suzworx/flywheel/issues/697)

## [0.58.0](https://github.com/suzworx/flywheel/compare/v0.57.1...v0.58.0) (2026-10-01)


### Features

* ship's preflight prints the integration branch's host rules and warns when stale greens can merge ([#734](https://github.com/suzworx/flywheel/issues/734)) ([bbba9a1](https://github.com/suzworx/flywheel/commit/bbba9a106cac440237840979962c7b87a6f1743f)), closes [#686](https://github.com/suzworx/flywheel/issues/686)
* validate and inspect check that the worker loaded every skill its brief names (skills-not-loaded) ([#732](https://github.com/suzworx/flywheel/issues/732)) ([5e80b86](https://github.com/suzworx/flywheel/commit/5e80b86da868b339365e4c023af7658821649ab9)), closes [#695](https://github.com/suzworx/flywheel/issues/695)

## [0.57.1](https://github.com/suzworx/flywheel/compare/v0.57.0...v0.57.1) (2026-10-01)


### Bug Fixes

* a lead-built unit's changed_lines and the panel's line count skip flywheel's own files ([#730](https://github.com/suzworx/flywheel/issues/730)) ([c664598](https://github.com/suzworx/flywheel/commit/c664598c4f454634b71bfcfe8ec9abf13172588d)), closes [#729](https://github.com/suzworx/flywheel/issues/729)

## [0.57.0](https://github.com/suzworx/flywheel/compare/v0.56.0...v0.57.0) (2026-10-01)


### Features

* factory and recover mark a lead-built unit "built by lead" with its changed lines ([#728](https://github.com/suzworx/flywheel/issues/728)) ([eafd540](https://github.com/suzworx/flywheel/commit/eafd54024b516bb76696a6066ef7e83fb672c63a)), closes [#722](https://github.com/suzworx/flywheel/issues/722)
* lead-built units are recorded and capped: inspect refuses a pass with no dispatched attempt over lead_built.max_changed_lines ([#726](https://github.com/suzworx/flywheel/issues/726)) ([3fe927e](https://github.com/suzworx/flywheel/commit/3fe927e35017283ed5ddb22c60e44575b35d735b)), closes [#722](https://github.com/suzworx/flywheel/issues/722)

## [0.56.0](https://github.com/suzworx/flywheel/compare/v0.55.0...v0.56.0) (2026-10-01)


### Features

* a brief names its agent skills: lint and run refuse a skill that is not installed where the worker loads skills ([#725](https://github.com/suzworx/flywheel/issues/725)) ([8b6d0ef](https://github.com/suzworx/flywheel/commit/8b6d0ef23b018bdb24150e100b1603a99f84b1d9)), closes [#695](https://github.com/suzworx/flywheel/issues/695)
* a fix unit proves its regression test: lint --probe and inspect require a gate that is red on the base tree ([#723](https://github.com/suzworx/flywheel/issues/723)) ([2d32ded](https://github.com/suzworx/flywheel/commit/2d32deddaae5fceb7a0dd5849c02c5fcc587fc78)), closes [#648](https://github.com/suzworx/flywheel/issues/648)

## [0.55.0](https://github.com/suzworx/flywheel/compare/v0.54.0...v0.55.0) (2026-10-01)


### Features

* doctor reads the integration branch's host rules and warns when merges are not held to up-to-date branches ([#720](https://github.com/suzworx/flywheel/issues/720)) ([76ac097](https://github.com/suzworx/flywheel/commit/76ac097a1106183a4315c8b787c845fca190baf8)), closes [#686](https://github.com/suzworx/flywheel/issues/686)
* FLYWHEEL_SLOT gives each working tree a unit slot for ports and databases ([#721](https://github.com/suzworx/flywheel/issues/721)) ([5273c4f](https://github.com/suzworx/flywheel/commit/5273c4fdfce7735770c12d978a66ed7d8fedea4c)), closes [#697](https://github.com/suzworx/flywheel/issues/697)
* lint warns on an end-to-end or integration gate with no gate that resets state ([#718](https://github.com/suzworx/flywheel/issues/718)) ([0afb834](https://github.com/suzworx/flywheel/commit/0afb8347ae52363356931a5d92bf25b8193eb4e6)), closes [#636](https://github.com/suzworx/flywheel/issues/636)

## [0.54.0](https://github.com/suzworx/flywheel/compare/v0.53.0...v0.54.0) (2026-09-30)


### Features

* lint.full_suite_paths sets a full-suite pattern per owns prefix; validate refuses a missing full suite ([#717](https://github.com/suzworx/flywheel/issues/717)) ([6d2a5a3](https://github.com/suzworx/flywheel/commit/6d2a5a3083d6c4fdef6ea64cd15946c6918b4a32)), closes [#652](https://github.com/suzworx/flywheel/issues/652)


### Performance

* recover indexes events by unit once; budget test on a 200-unit ledger ([#715](https://github.com/suzworx/flywheel/issues/715)) ([423da16](https://github.com/suzworx/flywheel/commit/423da16b64649bb1faf1fc616c172796af88dd7c)), closes [#628](https://github.com/suzworx/flywheel/issues/628)

## [0.53.0](https://github.com/suzworx/flywheel/compare/v0.52.0...v0.53.0) (2026-09-30)


### Features

* lint.full_suite_required makes a missing full-suite gate a lint problem and a run refusal ([#714](https://github.com/suzworx/flywheel/issues/714)) ([aca82d6](https://github.com/suzworx/flywheel/commit/aca82d6fde77e4a6ea54927c35f72e97da372a7f))
* validate records a masked pipeline as a failed gate ([#713](https://github.com/suzworx/flywheel/issues/713)) ([ef07708](https://github.com/suzworx/flywheel/commit/ef077085b79daf236698d3c04b178dfbe52ffaaa)), closes [#704](https://github.com/suzworx/flywheel/issues/704)


### Bug Fixes

* a claude worker cannot write under .claude/; lint and run refuse such owns, denials name it ([#711](https://github.com/suzworx/flywheel/issues/711)) ([62cbe87](https://github.com/suzworx/flywheel/commit/62cbe870f5ae02c64854fcdac3329e2cc2d01731)), closes [#696](https://github.com/suzworx/flywheel/issues/696)

## [0.52.0](https://github.com/suzworx/flywheel/compare/v0.51.0...v0.52.0) (2026-09-30)


### Features

* lint warns on a gate whose exit status is a filter's, not the checked command's ([#708](https://github.com/suzworx/flywheel/issues/708)) ([3c3151f](https://github.com/suzworx/flywheel/commit/3c3151fa929aa819594da52da85ed259e5d250c9)), closes [#704](https://github.com/suzworx/flywheel/issues/704)


### Bug Fixes

* an account-wide rate-limit window (five_hour, seven_day) pauses every model on the adapter ([#709](https://github.com/suzworx/flywheel/issues/709)) ([5d0b820](https://github.com/suzworx/flywheel/commit/5d0b820a03d800506eefdb00486796bb8c84bc29)), closes [#658](https://github.com/suzworx/flywheel/issues/658)

## [0.51.0](https://github.com/suzworx/flywheel/compare/v0.50.0...v0.51.0) (2026-09-30)


### Features

* lint resolves owns against the integration ref when the checkout is behind it; doctor warns when integration.branch is unset ([#707](https://github.com/suzworx/flywheel/issues/707)) ([0e97be4](https://github.com/suzworx/flywheel/commit/0e97be43d70ea461ce1442f0f234aafd1a503366)), closes [#694](https://github.com/suzworx/flywheel/issues/694)
* validate refuses git conflict markers in a unit's changed files, CRLF included ([#705](https://github.com/suzworx/flywheel/issues/705)) ([71a8e47](https://github.com/suzworx/flywheel/commit/71a8e47282f5539439fd0598ea8cfdd238c1c4e7)), closes [#698](https://github.com/suzworx/flywheel/issues/698)

## [0.50.0](https://github.com/suzworx/flywheel/compare/v0.49.0...v0.50.0) (2026-09-30)


### Features

* worker_policy.deny adds project command denies to every adapter's git deny list, never replacing it ([#702](https://github.com/suzworx/flywheel/issues/702)) ([f369345](https://github.com/suzworx/flywheel/commit/f36934528a6b5bbd5c819476db9807e8cf609992)), closes [#692](https://github.com/suzworx/flywheel/issues/692)


### Bug Fixes

* flywheel land --correct records a land_corrected event, so a wrong landing is fixed without rewriting the log ([#700](https://github.com/suzworx/flywheel/issues/700)) ([d38989c](https://github.com/suzworx/flywheel/commit/d38989c5befc103d01bd46f297f0f313b09345ee)), closes [#673](https://github.com/suzworx/flywheel/issues/673)
* owns: none declares a unit that owns no paths, instead of a path named none ([#703](https://github.com/suzworx/flywheel/issues/703)) ([17e74c7](https://github.com/suzworx/flywheel/commit/17e74c750b09f7d6d3c278d74ee1b95f9719e3a9)), closes [#693](https://github.com/suzworx/flywheel/issues/693)

## [0.49.0](https://github.com/suzworx/flywheel/compare/v0.48.1...v0.49.0) (2026-09-29)


### Features

* a pi adapter, so flywheel runs the pi coding agent as a worker ([#688](https://github.com/suzworx/flywheel/issues/688)) ([5226b6b](https://github.com/suzworx/flywheel/commit/5226b6b98086ded24452b855161466c4dcd8a5cd))

## [0.48.1](https://github.com/suzworx/flywheel/compare/v0.48.0...v0.48.1) (2026-09-29)


### Bug Fixes

* claude workers get a foreground shell limit from limits.shell_timeout (default 60m), so a full-suite gate no longer ends abandoned-job ([#689](https://github.com/suzworx/flywheel/issues/689)) ([de34e0b](https://github.com/suzworx/flywheel/commit/de34e0b3eba602274be09ea43713e946c0467ed2)), closes [#678](https://github.com/suzworx/flywheel/issues/678)
* flywheel land --commit verifies the commit resolves, is on the integration branch and touches the unit's files ([#690](https://github.com/suzworx/flywheel/issues/690)) ([1814001](https://github.com/suzworx/flywheel/commit/18140015c3afc99d5b9c5321ea38d9fd1a42aecc))


### Documentation

* README's CLI table covers fleet learnings and watch, the model catalog, factory actions, metrics and the ship ci step ([#684](https://github.com/suzworx/flywheel/issues/684)) ([338fca8](https://github.com/suzworx/flywheel/commit/338fca8404c6b742f1901e513e7f7e316194a28f))

## [0.48.0](https://github.com/suzworx/flywheel/compare/v0.47.0...v0.48.0) (2026-09-29)


### Features

* flywheel config validate checks each worker's model against flywheel's catalog, and init picks the agent CLI that is installed ([#682](https://github.com/suzworx/flywheel/issues/682)) ([4505523](https://github.com/suzworx/flywheel/commit/4505523523404afa3211aac29cbe7a360d90599a))

## [0.47.0](https://github.com/suzworx/flywheel/compare/v0.46.0...v0.47.0) (2026-09-29)


### Features

* flywheel factory acts on units: validate, inspect, resume and withdraw with a confirmation, marks, suspend and resume, --readonly and hotkeys.json ([#680](https://github.com/suzworx/flywheel/issues/680)) ([46de512](https://github.com/suzworx/flywheel/commit/46de512f152eb61f20b416cc8e780365fde34822))


### Bug Fixes

* flywheel rebase starts from the branch's real fork point after a hand rebase, validate reports base drift, and rebase re-runs worktree.setup ([#679](https://github.com/suzworx/flywheel/issues/679)) ([2e121aa](https://github.com/suzworx/flywheel/commit/2e121aa211e1e044b8c62fa8561c6651abb555c7)), closes [#672](https://github.com/suzworx/flywheel/issues/672)
* ship's ci step fails when a check named in ship.required_checks concluded SKIPPED or NEUTRAL ([#681](https://github.com/suzworx/flywheel/issues/681)) ([e13c5d4](https://github.com/suzworx/flywheel/commit/e13c5d4159807ebf16eebc60207708546993f1f2)), closes [#653](https://github.com/suzworx/flywheel/issues/653)
* workers are denied git fetch and git pull on both adapters ([#676](https://github.com/suzworx/flywheel/issues/676)) ([afefba9](https://github.com/suzworx/flywheel/commit/afefba9a525dc8fb8e7b34c7773ad0a4c4bc0b92)), closes [#671](https://github.com/suzworx/flywheel/issues/671)

## [0.46.0](https://github.com/suzworx/flywheel/compare/v0.45.0...v0.46.0) (2026-09-29)


### Features

* flywheel factory's WIP chart is a cumulative flow diagram with one band per stage, computed in one pass over the ledger ([#674](https://github.com/suzworx/flywheel/issues/674)) ([d88e5d9](https://github.com/suzworx/flywheel/commit/d88e5d9aa7a401ef75bed4d6ee1c564a27e53c58))

## [0.45.0](https://github.com/suzworx/flywheel/compare/v0.44.0...v0.45.0) (2026-09-29)


### Features

* a live demo on the Pages site, a real session replayed and the real factory view to drive, from flywheel factory --keys --frames ([#663](https://github.com/suzworx/flywheel/issues/663)) ([c806406](https://github.com/suzworx/flywheel/commit/c806406c614e6acd4296d00c8d6940c140e212a4))
* flywheel lint and run refuse a gate line that is not a command, such as placeholder text in a delta ([#669](https://github.com/suzworx/flywheel/issues/669)) ([1288f7e](https://github.com/suzworx/flywheel/commit/1288f7eeb0b2bb7642eb8da366d752d23a0f0694)), closes [#662](https://github.com/suzworx/flywheel/issues/662)


### Bug Fixes

* an appended event's timestamp is strictly after the log's last event, so a re-plan never sorts before the finish it follows ([#667](https://github.com/suzworx/flywheel/issues/667)) ([28e2506](https://github.com/suzworx/flywheel/commit/28e2506e0e97f4a101b8dbc601b822113ea0e756)), closes [#650](https://github.com/suzworx/flywheel/issues/650)
* flywheel run records a refused dispatch, and preflight no longer holds the dispatch lock ([#661](https://github.com/suzworx/flywheel/issues/661)) ([96ad5f8](https://github.com/suzworx/flywheel/commit/96ad5f8290198c9ac24df77c1dc8cbfaa5569f2e)), closes [#651](https://github.com/suzworx/flywheel/issues/651)
* flywheel ship's ci step waits for the checks CI actually runs, so an external status that passes at once cannot merge a PR before its jobs start ([#645](https://github.com/suzworx/flywheel/issues/645)) ([c1482e0](https://github.com/suzworx/flywheel/commit/c1482e04ddfd317fdc690491e4978c278e6aaf4e))


### Documentation

* an Agents tab on the Pages site, one page for AI coding agents to understand and adopt flywheel, plus llms.txt ([#660](https://github.com/suzworx/flywheel/issues/660)) ([dae4faa](https://github.com/suzworx/flywheel/commit/dae4faab16955d50c04519015ec524221f47ccd7))
* link the Agents page and llms.txt from the homepage and the README ([#664](https://github.com/suzworx/flywheel/issues/664)) ([8b6ace0](https://github.com/suzworx/flywheel/commit/8b6ace03add9ee9a2fc369cd45f0c47f2bb3c416))
* neutral example data in the fleet and screens pages, and the fleet screen marked shipped ([#665](https://github.com/suzworx/flywheel/issues/665)) ([b5ad64b](https://github.com/suzworx/flywheel/commit/b5ad64bc99e6179488c3866a0894630d34d2436b))

## [0.44.0](https://github.com/suzworx/flywheel/compare/v0.43.0...v0.44.0) (2026-09-29)


### Features

* flywheel lint warns when a gate calls a JavaScript test runner the repository does not use ([#655](https://github.com/suzworx/flywheel/issues/655)) ([a10bcd1](https://github.com/suzworx/flywheel/commit/a10bcd1c629afddca1d3d2d856beeb111ac55a89)), closes [#646](https://github.com/suzworx/flywheel/issues/646)
* flywheel validate labels an outside-owns change that is line endings or whitespace only ([#656](https://github.com/suzworx/flywheel/issues/656)) ([72342a3](https://github.com/suzworx/flywheel/commit/72342a33e17474fe5bc32b453563ee5853aa07af)), closes [#647](https://github.com/suzworx/flywheel/issues/647)


### Bug Fixes

* flywheel recover reads the integration branch's squash history once per call, not once per unit ([#654](https://github.com/suzworx/flywheel/issues/654)) ([0757299](https://github.com/suzworx/flywheel/commit/07572990bdb9f31a5a53fc6647c52bea3e488a9b))

## [0.43.0](https://github.com/suzworx/flywheel/compare/v0.42.0...v0.43.0) (2026-09-27)


### Features

* flywheel factory's :ctx view lists every factory in the fleet, and Enter or --ctx switches the view to one ([#644](https://github.com/suzworx/flywheel/issues/644)) ([de7187b](https://github.com/suzworx/flywheel/commit/de7187b96da0e958baa84b33968ad8494564beac))

## [0.42.0](https://github.com/suzworx/flywheel/compare/v0.41.0...v0.42.0) (2026-09-27)


### Features

* a brief preflight: line runs a command that must pass before flywheel run dispatches ([#641](https://github.com/suzworx/flywheel/issues/641)) ([048acf0](https://github.com/suzworx/flywheel/commit/048acf0a7a3b1ecc0b9137706b617fd22572c751)), closes [#635](https://github.com/suzworx/flywheel/issues/635)
* flywheel factory's andon names each unit's next step, the unit log tab follows the worker's run, metrics split by model and worker, and refresh is fast on large ledgers ([#632](https://github.com/suzworx/flywheel/issues/632)) ([53fcf33](https://github.com/suzworx/flywheel/commit/53fcf337dbcc540eda3c0e0e95396a810740cd99))
* flywheel ship signs what it lands: a Shipped-by: trailer and a PR footer carrying the unit's evidence ([#638](https://github.com/suzworx/flywheel/issues/638)) ([597a8ee](https://github.com/suzworx/flywheel/commit/597a8ee4f26a4e358621adecb6aa044d341960da))


### Bug Fixes

* flywheel doctor feeds a stdin-prompting adapter its probe prompt, launches it as run does, and says why a probe errored ([#642](https://github.com/suzworx/flywheel/issues/642)) ([8b77e45](https://github.com/suzworx/flywheel/commit/8b77e45a45c8fd76e2ccdd47a192531146bbc5b1)), closes [#637](https://github.com/suzworx/flywheel/issues/637)

## [0.41.0](https://github.com/suzworx/flywheel/compare/v0.40.0...v0.41.0) (2026-09-27)


### Features

* flywheel fleet watch reports what is new across the fleet, baselines its first run, runs from the OS scheduler, and seeds the learnings queue ([#633](https://github.com/suzworx/flywheel/issues/633)) ([208404d](https://github.com/suzworx/flywheel/commit/208404d1810d5abe15a2fa88485994a09d7dd4fd))


### Bug Fixes

* flywheel recover reads no world for landed units and hashes each workdir's tree once ([#634](https://github.com/suzworx/flywheel/issues/634)) ([4f5c165](https://github.com/suzworx/flywheel/commit/4f5c16558e23e3e0ba6e8e256b249ed1bebef197))
* git-write blames a worker only for its own git writes: fetched tags and another process's renames are informational, and config reads pass the guard ([#629](https://github.com/suzworx/flywheel/issues/629)) ([5202551](https://github.com/suzworx/flywheel/commit/5202551acf9eecc958b832b1da65a3c08156b618))

## [0.40.0](https://github.com/suzworx/flywheel/compare/v0.39.0...v0.40.0) (2026-09-27)


### Features

* flywheel factory feels like k9s: instant keys with a background refresh, state colours, change flash, fullscreen and log keys, and skins ([#614](https://github.com/suzworx/flywheel/issues/614)) ([df77ef9](https://github.com/suzworx/flywheel/commit/df77ef9f040526c5be30f1288ee0b78ba020ea4d))
* flywheel fleet learnings: every learning across the fleet, de-duplicated, in a durable pending queue drained with --done ([#625](https://github.com/suzworx/flywheel/issues/625)) ([68eb9b1](https://github.com/suzworx/flywheel/commit/68eb9b1c70cefff1a02fa0c5c59f0392af1a0b6b))


### Bug Fixes

* a resumed attempt that only wraps up an earlier attempt's writes on the same session is not no-writes ([#626](https://github.com/suzworx/flywheel/issues/626)) ([2f01ad4](https://github.com/suzworx/flywheel/commit/2f01ad4f2292126c81de8b34dd3f62de18107175)), closes [#592](https://github.com/suzworx/flywheel/issues/592)
* an amended event records a brief's drift like a planned one, so brief-drift stops warning after the advice is followed ([#622](https://github.com/suzworx/flywheel/issues/622)) ([2bdcc75](https://github.com/suzworx/flywheel/commit/2bdcc75a0fcb05df1cc3dcdb90b55ab295cbdc53)), closes [#617](https://github.com/suzworx/flywheel/issues/617)
* metrics WIP leaves out stale units and reports them as stale ([#624](https://github.com/suzworx/flywheel/issues/624)) ([ff59f9b](https://github.com/suzworx/flywheel/commit/ff59f9b6fcc93bc091ffb873aaeb4c5474eb3096)), closes [#590](https://github.com/suzworx/flywheel/issues/590)


### Documentation

* the Screens page and feature docs match what the factory view and fleet do today ([#623](https://github.com/suzworx/flywheel/issues/623)) ([effe26d](https://github.com/suzworx/flywheel/commit/effe26d1eaa9bb4e862fd906b59cda4533fd6a67))

## [0.39.0](https://github.com/suzworx/flywheel/compare/v0.38.0...v0.39.0) (2026-09-27)


### Features

* review.panel_min_lines gives a small diff one reviewer instead of the full panel, recorded in the ledger ([#616](https://github.com/suzworx/flywheel/issues/616)) ([69cae49](https://github.com/suzworx/flywheel/commit/69cae49981aee8b096225a8c5aac3b8853c2b2d4)), closes [#459](https://github.com/suzworx/flywheel/issues/459)


### Bug Fixes

* a resumed session carries its PLAN check-in over instead of raising a false no-plan ([#613](https://github.com/suzworx/flywheel/issues/613)) ([764b355](https://github.com/suzworx/flywheel/commit/764b355b0304014b0c3831e708732f914beaebb1))
* fleet status shows a git worktree's own activity, not a copy of its root's history ([#618](https://github.com/suzworx/flywheel/issues/618)) ([ee0e9ae](https://github.com/suzworx/flywheel/commit/ee0e9ae57b061c70455929a4299a32526576b7c5)), closes [#608](https://github.com/suzworx/flywheel/issues/608)

## [0.38.0](https://github.com/suzworx/flywheel/compare/v0.37.0...v0.38.0) (2026-09-27)


### Features

* flywheel factory shows header stats, a :pulse dashboard and a :metrics table, and every number drills to its chart and the units behind it ([#611](https://github.com/suzworx/flywheel/issues/611)) ([3c63a64](https://github.com/suzworx/flywheel/commit/3c63a647ead3b3335000c1828773a76217108679))

## [0.37.0](https://github.com/suzworx/flywheel/compare/v0.36.0...v0.37.0) (2026-09-27)


### Features

* a factory metrics engine over the ledger (flow, quality, reliability, cost, capacity) and flywheel stats --metrics ([#598](https://github.com/suzworx/flywheel/issues/598)) ([c2ebe34](https://github.com/suzworx/flywheel/commit/c2ebe341702e2e82963c100f805ddbf69614462f))
* flywheel factory navigation: history, filter modes, sorting, tree, health, learnings and checkpoints views, and search across the ledger and logs ([#596](https://github.com/suzworx/flywheel/issues/596)) ([196f889](https://github.com/suzworx/flywheel/commit/196f889046427c72d1431b9d4bc814564cfb2cbf))
* flywheel factory unit detail answers why: a plain why line, a timeline with labelled gaps, tabs, a WHY column and a key menu that wraps ([#601](https://github.com/suzworx/flywheel/issues/601)) ([853c4fc](https://github.com/suzworx/flywheel/commit/853c4fc339e69d6c690eaacfc0c0fe099c1a51e0))
* flywheel fleet add, remove, list and status: a registry of factory roots, discovery of every ledger under them, and one merged status table ([#604](https://github.com/suzworx/flywheel/issues/604)) ([81d9159](https://github.com/suzworx/flywheel/commit/81d91597ab62689d76d4bf3b27a145a999ab2b8d))
* terminal chart primitives for the factory dashboards: sparkline, bars, cumulative flow, histogram, control chart and heatmap ([#606](https://github.com/suzworx/flywheel/issues/606)) ([346349f](https://github.com/suzworx/flywheel/commit/346349f65c09161c1d88501d23aecde285ea6cd2))
* the factory freezes itself when every model's tokens run out and thaws and resumes each stopped unit in its own session when they return ([#600](https://github.com/suzworx/flywheel/issues/600)) ([79e41af](https://github.com/suzworx/flywheel/commit/79e41afb5e495b8e30136017c5bd626c2876d522))


### Bug Fixes

* a repo lock waiter keeps waiting while the lock changes hands, and fails only when one holder keeps it for the whole wait ([#593](https://github.com/suzworx/flywheel/issues/593)) ([553ce2e](https://github.com/suzworx/flywheel/commit/553ce2e7846bf9c30482c26437b33cdfcd18a51d))
* a ship rerun re-merges when the integration branch moved, and name-resolution failures are retried ([#599](https://github.com/suzworx/flywheel/issues/599)) ([e38ccf9](https://github.com/suzworx/flywheel/commit/e38ccf93ae21794d12e7cbf3bb13542dd047df46)), closes [#577](https://github.com/suzworx/flywheel/issues/577)
* ship never merges a PR whose CI ran on an integration commit that is no longer the tip ([#610](https://github.com/suzworx/flywheel/issues/610)) ([a533edc](https://github.com/suzworx/flywheel/commit/a533edc182acbb0f7f8a7a5870ce454847062e69)), closes [#591](https://github.com/suzworx/flywheel/issues/591)
* the owns check never charges a unit with commits reachable from the integration branch ([#597](https://github.com/suzworx/flywheel/issues/597)) ([e645e44](https://github.com/suzworx/flywheel/commit/e645e4479783e4b75341c5d4eeeb71a4c6fd37eb)), closes [#581](https://github.com/suzworx/flywheel/issues/581)


### Performance

* fleet status summarises each ledger in one pass, in parallel, and folds idle worktree ledgers ([#609](https://github.com/suzworx/flywheel/issues/609)) ([548f08c](https://github.com/suzworx/flywheel/commit/548f08cf8c3ce6c8b52cc0b8f7e6435fd4fe17e0))

## [0.36.0](https://github.com/suzworx/flywheel/compare/v0.35.0...v0.36.0) (2026-09-27)


### Features

* agent review spend is attributed to the unit: flywheel cost, the unit cost cap, the wave budget and the floor count it ([#580](https://github.com/suzworx/flywheel/issues/580)) ([4ef1088](https://github.com/suzworx/flywheel/commit/4ef1088c3f1eb8d150a6c49e7be552a978d9951c))
* flywheel factory gets a k9s-style layout: a header with context, state and a per-view key menu, breadcrumbs, a flash line, and Ctrl-E/G/W/R ([#587](https://github.com/suzworx/flywheel/issues/587)) ([577f3ea](https://github.com/suzworx/flywheel/commit/577f3eabc260f205bc7474f4078b46cdcef719fe))
* flywheel schedule installs an OS scheduled task that runs the controller, so the factory wakes with no process running ([#582](https://github.com/suzworx/flywheel/issues/582)) ([06cb911](https://github.com/suzworx/flywheel/commit/06cb9113eb55f97aa71272798d4ca200e4bd5ed5))
* flywheel suspend --stop stops live workers with their work checkpointed and sessions kept, and resume continues each exactly ([#584](https://github.com/suzworx/flywheel/issues/584)) ([154e556](https://github.com/suzworx/flywheel/commit/154e556b0c1dd097fc6b43df636185d443776890))
* flywheel suspend and resume freeze and thaw the factory; while suspended every dispatch path refuses ([#578](https://github.com/suzworx/flywheel/issues/578)) ([d0e2c44](https://github.com/suzworx/flywheel/commit/d0e2c44e924fda91017a10b4042311606a8b2eb6))


### Documentation

* the site covers freeze and schedule, and a Screens page shows the planned factory view with each screen's status ([#589](https://github.com/suzworx/flywheel/issues/589)) ([b23ebdc](https://github.com/suzworx/flywheel/commit/b23ebdc90aa238deb2118939d96f76521704571a))

## [0.35.0](https://github.com/suzworx/flywheel/compare/v0.34.0...v0.35.0) (2026-09-27)


### Features

* a per-unit cost cap, limits.unit_cost_usd, refused at dispatch and enforced live ([#575](https://github.com/suzworx/flywheel/issues/575)) ([74926e1](https://github.com/suzworx/flywheel/commit/74926e1cb5e289265c923bf5179938d2fbebb855))
* lint --probe --task records gate probes, and validate and explain name a gate that already failed before dispatch ([#573](https://github.com/suzworx/flywheel/issues/573)) ([58ec63b](https://github.com/suzworx/flywheel/commit/58ec63b01bde1615cb1ccfd148c2b03c53bd4112)), closes [#544](https://github.com/suzworx/flywheel/issues/544)

## [0.34.0](https://github.com/suzworx/flywheel/compare/v0.33.0...v0.34.0) (2026-09-26)


### Features

* max_turns is configurable per claude worker and in limits, replacing the hard-coded --max-turns 200 ([#567](https://github.com/suzworx/flywheel/issues/567)) ([c64230c](https://github.com/suzworx/flywheel/commit/c64230cab1dc94d7a893609fea41124ca9652052))


### Documentation

* links from the docs pages to the README and HUMAN.md work on the site too ([#570](https://github.com/suzworx/flywheel/issues/570)) ([e116d3c](https://github.com/suzworx/flywheel/commit/e116d3c324ef5df06ff0a4c4dce0947af962f54d))
* README leads with what flywheel is, install and a 60-second offline tour, maps the docs, and lists every command accurately ([#564](https://github.com/suzworx/flywheel/issues/564)) ([dcec478](https://github.com/suzworx/flywheel/commit/dcec4789273a43950aee0c557856f35c216ad609))
* README's CLI table lists each command once ([#569](https://github.com/suzworx/flywheel/issues/569)) ([d18e887](https://github.com/suzworx/flywheel/commit/d18e88763543b88fb33e072b1d9712299e81c9ae))
* the lead skill describes today's factory, every anchor in the skills resolves, and run's help lists --session ([#566](https://github.com/suzworx/flywheel/issues/566)) ([d1d4d93](https://github.com/suzworx/flywheel/commit/d1d4d93cd7cf93f5e6ed2d5cbb0bed693713c729))

## [0.33.0](https://github.com/suzworx/flywheel/compare/v0.32.0...v0.33.0) (2026-09-26)


### Features

* a brief's needs-env: names env vars; run and validate refuse while one is unset ([#559](https://github.com/suzworx/flywheel/issues/559)) ([1bbb67f](https://github.com/suzworx/flywheel/commit/1bbb67f8f780ab61108653371c0600f7f3f61692)), closes [#534](https://github.com/suzworx/flywheel/issues/534)
* an attempt in its task worktree is checkpointed every limits.checkpoint_every while it runs ([#549](https://github.com/suzworx/flywheel/issues/549)) ([ad01906](https://github.com/suzworx/flywheel/commit/ad019066ee1142896a2d38213f13ea735ebb58e7))
* flywheel ship runs a unit's local shipping steps, preflight, commit, merge of the integration branch and gates, one shipped event each, resumable ([#558](https://github.com/suzworx/flywheel/issues/558)) ([dabb9c5](https://github.com/suzworx/flywheel/commit/dabb9c5b97acf683522f4f6d9f6d083362893994))
* flywheel ship takes a passed unit all the way to landed: push, PR, CI, squash merge, landed and closing the issue ([#562](https://github.com/suzworx/flywheel/issues/562)) ([dfff92c](https://github.com/suzworx/flywheel/commit/dfff92cec11df144d120e96efac02e58551c71b0)), closes [#457](https://github.com/suzworx/flywheel/issues/457)
* lint --probe runs each gate once on the base tree before dispatch ([#557](https://github.com/suzworx/flywheel/issues/557)) ([d4544e9](https://github.com/suzworx/flywheel/commit/d4544e98647b1d22d4c146b6dab082e5144cdde7))
* run --workdir dispatches into a lead-prepared worktree while logging to the main ledger ([#565](https://github.com/suzworx/flywheel/issues/565)) ([c79ac1f](https://github.com/suzworx/flywheel/commit/c79ac1f0c8dbc2de377ade05778ad1ae95d23b3c)), closes [#545](https://github.com/suzworx/flywheel/issues/545)
* the controller records a health event on an interval, and status --health prints it or reports it stale ([#553](https://github.com/suzworx/flywheel/issues/553)) ([6fa0444](https://github.com/suzworx/flywheel/commit/6fa0444a7e4e0232344b256f354b6fd2fc72ce20)), closes [#528](https://github.com/suzworx/flywheel/issues/528)
* the controller resumes rate-limited units once their model's limit resets, and runs controller.notify for each ([#546](https://github.com/suzworx/flywheel/issues/546)) ([d60baac](https://github.com/suzworx/flywheel/commit/d60baacee0e2059a1f6fb0e927d33a6c55849269))


### Bug Fixes

* a new task worktree branches from integration.branch, not the checkout's HEAD ([#556](https://github.com/suzworx/flywheel/issues/556)) ([e593ec5](https://github.com/suzworx/flywheel/commit/e593ec5fa466e7804ef0b6f9fcee3cdfcbcdfa32)), closes [#550](https://github.com/suzworx/flywheel/issues/550)
* a stale health record is an andon on the floor, and health's finished count excludes rate-limited units ([#563](https://github.com/suzworx/flywheel/issues/563)) ([da5abe7](https://github.com/suzworx/flywheel/commit/da5abe73332e37352fbdc9e3cf889171583e27f7)), closes [#552](https://github.com/suzworx/flywheel/issues/552)
* an attempt that finishes before step 20 with no PLAN check-in records no-plan at finish ([#551](https://github.com/suzworx/flywheel/issues/551)) ([a477784](https://github.com/suzworx/flywheel/commit/a47778484fefd3b6a9e0486828ba6fede54906dd)), closes [#533](https://github.com/suzworx/flywheel/issues/533)
* config set and get know a worker's permission_mode, -- ends config's flags, and the help drops its stale key list ([#547](https://github.com/suzworx/flywheel/issues/547)) ([616a088](https://github.com/suzworx/flywheel/commit/616a0886b10154d3643819af1ce438fafb18d53e)), closes [#543](https://github.com/suzworx/flywheel/issues/543)


### Documentation

* PROTOCOL.md says what the code does, and has a table of contents ([#555](https://github.com/suzworx/flywheel/issues/555)) ([d711cdf](https://github.com/suzworx/flywheel/commit/d711cdf7b12b5cecc362a3fdf3ff4c21314cd487))
* quickstart and concepts match today's CLI: latest release, four adapters, every exit code, real messages and links ([#560](https://github.com/suzworx/flywheel/issues/560)) ([cb25a5a](https://github.com/suzworx/flywheel/commit/cb25a5adbc67150c01cc6e1bf1ef4634e21c66c6))
* the Pages site renders every docs page with one layout and nav, and the landing page is accurate and shareable ([#561](https://github.com/suzworx/flywheel/issues/561)) ([b6b3f06](https://github.com/suzworx/flywheel/commit/b6b3f06761fe8fa5526154e504f9a8f0f8f0abd7))

## [0.32.0](https://github.com/suzworx/flywheel/compare/v0.31.0...v0.32.0) (2026-09-26)


### Features

* claude workers take a per-worker permission_mode, a denied tool raises the andon while the run is live, and lint warns when a brief needs web tools the worker lacks ([#535](https://github.com/suzworx/flywheel/issues/535)) ([a9a2f09](https://github.com/suzworx/flywheel/commit/a9a2f09555ff3da34530e5dab45e5d77dc58c4ba)), closes [#526](https://github.com/suzworx/flywheel/issues/526)


### Bug Fixes

* flywheel config set and get know integration.branch ([#539](https://github.com/suzworx/flywheel/issues/539)) ([c0b38b5](https://github.com/suzworx/flywheel/commit/c0b38b5aed8603244d13197004bc6b653ddab632)), closes [#529](https://github.com/suzworx/flywheel/issues/529)
* flywheel lint labels each line problem: or warning: and ends with a count line ([#540](https://github.com/suzworx/flywheel/issues/540)) ([5464d91](https://github.com/suzworx/flywheel/commit/5464d915c8398c3576dc22f7e2adeedbc3b64bb2)), closes [#532](https://github.com/suzworx/flywheel/issues/532)

## [0.31.0](https://github.com/suzworx/flywheel/compare/v0.30.0...v0.31.0) (2026-09-26)


### Features

* flywheel brief --from-issue writes a linted brief from a tracker issue and records planned with the issue ([#527](https://github.com/suzworx/flywheel/issues/527)) ([5bb46db](https://github.com/suzworx/flywheel/commit/5bb46dba29b37ca74195f9c4c856cb06379cccbe)), closes [#457](https://github.com/suzworx/flywheel/issues/457)


### Bug Fixes

* the ledger is committed: doctor warns when it is untracked, git-ignored or lacks merge=union, and every doc agrees ([#531](https://github.com/suzworx/flywheel/issues/531)) ([228fa75](https://github.com/suzworx/flywheel/commit/228fa75a92288023e184c3c4a6fffd8cec90e0ea)), closes [#464](https://github.com/suzworx/flywheel/issues/464)

## [0.30.0](https://github.com/suzworx/flywheel/compare/v0.29.0...v0.30.0) (2026-09-26)


### Features

* flywheel run --worktree --base &lt;ref&gt; branches a unit from a named base without checking it out ([#521](https://github.com/suzworx/flywheel/issues/521)) ([cf79598](https://github.com/suzworx/flywheel/commit/cf79598b912b2b90ba757d3243c5d3c096f997b9)), closes [#456](https://github.com/suzworx/flywheel/issues/456)
* flywheel supervise --resume-limited re-dispatches a rate-limited unit once its model's reset has passed ([#519](https://github.com/suzworx/flywheel/issues/519)) ([daf126e](https://github.com/suzworx/flywheel/commit/daf126e0e4d63dbef27b307785f79973a729d14a)), closes [#472](https://github.com/suzworx/flywheel/issues/472)
* integration.branch names the branch units integrate into, read by rebase, stacked detection, review --group, calibrate, init --ci and doctor ([#520](https://github.com/suzworx/flywheel/issues/520)) ([bac9700](https://github.com/suzworx/flywheel/commit/bac97009915d1a450db99544d8b3bef1c08e082f)), closes [#456](https://github.com/suzworx/flywheel/issues/456)
* route by task kind: a brief kind: header, per-kind scores and per-kind model choice ([#517](https://github.com/suzworx/flywheel/issues/517)) ([e13736a](https://github.com/suzworx/flywheel/commit/e13736af25fb5cc27dc1523b0852f67db3f93bd7)), closes [#475](https://github.com/suzworx/flywheel/issues/475)


### Bug Fixes

* flywheel run refuses a second dispatch of a task whose attempt is still in flight ([#524](https://github.com/suzworx/flywheel/issues/524)) ([712268a](https://github.com/suzworx/flywheel/commit/712268a184203cf18a439317b5aaf4c548e8c557)), closes [#522](https://github.com/suzworx/flywheel/issues/522)

## [0.29.0](https://github.com/suzworx/flywheel/compare/v0.28.0...v0.29.0) (2026-09-26)


### Features

* evidence-based model routing picks each fresh dispatch's model from the scoreboard ([#516](https://github.com/suzworx/flywheel/issues/516)) ([e78f90d](https://github.com/suzworx/flywheel/commit/e78f90d365f7fe0c0b6da80c4e91521ba33137e9)), closes [#474](https://github.com/suzworx/flywheel/issues/474)
* flywheel ledger backup writes a verified, point-in-time copy of the ledger ([#514](https://github.com/suzworx/flywheel/issues/514)) ([77bd620](https://github.com/suzworx/flywheel/commit/77bd620c695d86b79d3fe843abfe569638dcbe59)), closes [#464](https://github.com/suzworx/flywheel/issues/464)

## [0.28.0](https://github.com/suzworx/flywheel/compare/v0.27.0...v0.28.0) (2026-09-26)


### Features

* flywheel doctor warns when git tracks the ledger ([#511](https://github.com/suzworx/flywheel/issues/511)) ([5e00c72](https://github.com/suzworx/flywheel/commit/5e00c7272bd27151c8c7b22ec86c6a759047471c)), closes [#464](https://github.com/suzworx/flywheel/issues/464)
* flywheel stats --by model scores each adapter, model and variant from the ledger ([#513](https://github.com/suzworx/flywheel/issues/513)) ([acca0a8](https://github.com/suzworx/flywheel/commit/acca0a8cfb9dd8df4a64f53c1e5808a8bb615988)), closes [#473](https://github.com/suzworx/flywheel/issues/473)

## [0.27.0](https://github.com/suzworx/flywheel/compare/v0.26.0...v0.27.0) (2026-09-26)


### Features

* dispatched records the lead session, and recover groups integrity failures by it ([#509](https://github.com/suzworx/flywheel/issues/509)) ([6dbce9e](https://github.com/suzworx/flywheel/commit/6dbce9e933f45e61f07c24ef330480698f5dc351)), closes [#472](https://github.com/suzworx/flywheel/issues/472)

## [0.26.0](https://github.com/suzworx/flywheel/compare/v0.25.3...v0.26.0) (2026-09-26)


### Features

* needs-state (install) runs the package manager's offline install in a unit's worktree ([#508](https://github.com/suzworx/flywheel/issues/508)) ([e6d2cea](https://github.com/suzworx/flywheel/commit/e6d2cea527d04e2492423f5a9f8fbbae203a3366)), closes [#460](https://github.com/suzworx/flywheel/issues/460)


### Bug Fixes

* needs-state (copy) and worktree.carry copy git-ignored files into a unit's worktree at dispatch ([#503](https://github.com/suzworx/flywheel/issues/503)) ([27c64a4](https://github.com/suzworx/flywheel/commit/27c64a4792a3f1f769fdd6d6af57b683137f620f)), closes [#471](https://github.com/suzworx/flywheel/issues/471)
* open review findings outside a unit's owns show as needs-owner on the floor and in recover ([#504](https://github.com/suzworx/flywheel/issues/504)) ([5ff293f](https://github.com/suzworx/flywheel/commit/5ff293f75eb0f3d3b6c71baa45fa5795bb55bbc6)), closes [#458](https://github.com/suzworx/flywheel/issues/458)
* the review agent judges against the brief plus every correction delta since the latest fresh attempt ([#505](https://github.com/suzworx/flywheel/issues/505)) ([4184c50](https://github.com/suzworx/flywheel/commit/4184c50aaae27d8b57606e8aaf74ed01b337dd03)), closes [#458](https://github.com/suzworx/flywheel/issues/458)

## [0.25.3](https://github.com/suzworx/flywheel/compare/v0.25.2...v0.25.3) (2026-09-26)


### Bug Fixes

* a denied worker command names the deny pattern and the segment that matched ([#499](https://github.com/suzworx/flywheel/issues/499)) ([cc9eee7](https://github.com/suzworx/flywheel/commit/cc9eee78d2a518e73349f154736c60f83f97afe9)), closes [#497](https://github.com/suzworx/flywheel/issues/497)
* flywheel log --base records a hand rebase as a rebased event ([#500](https://github.com/suzworx/flywheel/issues/500)) ([0ad7067](https://github.com/suzworx/flywheel/commit/0ad7067a5ec95f8844ebf36a752157c0159d288c)), closes [#498](https://github.com/suzworx/flywheel/issues/498)
* the review agent may run the unit's own gate commands, read-only gh issue/pr view, and review.allowed_tools ([#501](https://github.com/suzworx/flywheel/issues/501)) ([71159e2](https://github.com/suzworx/flywheel/commit/71159e2f1a4336b99688015c45ebbb02ca7dc920)), closes [#469](https://github.com/suzworx/flywheel/issues/469)

## [0.25.2](https://github.com/suzworx/flywheel/compare/v0.25.1...v0.25.2) (2026-09-26)


### Bug Fixes

* a crashed review-panel dimension is recorded as crashed, retried once, and no longer stops the round or the fix loop ([#495](https://github.com/suzworx/flywheel/issues/495)) ([86ad5b6](https://github.com/suzworx/flywheel/commit/86ad5b6eccb124e421bc8903d1571e2c46461a7e)), closes [#469](https://github.com/suzworx/flywheel/issues/469)
* review --fix corrects with the worker that built the unit, a resume never crosses adapters, and --panel names where its reviewer comes from ([#496](https://github.com/suzworx/flywheel/issues/496)) ([2af9cab](https://github.com/suzworx/flywheel/commit/2af9cab06689809f5265deb67f27914d00dd0b82)), closes [#469](https://github.com/suzworx/flywheel/issues/469)
* warn when a linked needs-state directory holds links into the main checkout, and refuse with worktree.strict_links ([#493](https://github.com/suzworx/flywheel/issues/493)) ([2ab8102](https://github.com/suzworx/flywheel/commit/2ab8102f76c62bf81bb840916dfa5ad74b63f703)), closes [#460](https://github.com/suzworx/flywheel/issues/460)

## [0.25.1](https://github.com/suzworx/flywheel/compare/v0.25.0...v0.25.1) (2026-09-26)


### Bug Fixes

* a correction delta without a brief header warns and still links the base brief's needs-state ([#489](https://github.com/suzworx/flywheel/issues/489)) ([c308656](https://github.com/suzworx/flywheel/commit/c30865648f5e59f87a46ec10360b58b52c9b8d4d)), closes [#472](https://github.com/suzworx/flywheel/issues/472)
* flywheel run --resume waits out a paused model and resumes with the continue delta, and recover names that command ([#491](https://github.com/suzworx/flywheel/issues/491)) ([79f4e6c](https://github.com/suzworx/flywheel/commit/79f4e6c01cd48b1f248daa638dec6cb8bdad493d)), closes [#472](https://github.com/suzworx/flywheel/issues/472)
* worktree.setup resolves a root-relative script, and on Windows gates, setup and notify run in Git's bash, never the WSL launcher ([#492](https://github.com/suzworx/flywheel/issues/492)) ([c8260a3](https://github.com/suzworx/flywheel/commit/c8260a3bf159b45e7902c6a362241db721c61b98)), closes [#471](https://github.com/suzworx/flywheel/issues/471)

## [0.25.0](https://github.com/suzworx/flywheel/compare/v0.24.0...v0.25.0) (2026-09-26)


### Features

* a withdrawn event takes a planned unit back, and planning an id whose fw/&lt;task&gt; branch another worktree holds warns ([#488](https://github.com/suzworx/flywheel/issues/488)) ([5b6de2b](https://github.com/suzworx/flywheel/commit/5b6de2b31dff1efc92b396066a85f7b8fe69881b)), closes [#479](https://github.com/suzworx/flywheel/issues/479)


### Bug Fixes

* gates and workers see the unit's base commit as FLYWHEEL_BASE, and lint warns on a git diff --check gate with no revision ([#487](https://github.com/suzworx/flywheel/issues/487)) ([12b54cb](https://github.com/suzworx/flywheel/commit/12b54cbeeebbae955b52475595a97796598177a3)), closes [#470](https://github.com/suzworx/flywheel/issues/470)
* re-planning a task id that has attempts warns (--replan silences it) and leaves a clean planned row on the floor ([#485](https://github.com/suzworx/flywheel/issues/485)) ([cfa9940](https://github.com/suzworx/flywheel/commit/cfa9940b1eeb288706fe9ef0d14d46e764508b4f)), closes [#476](https://github.com/suzworx/flywheel/issues/476)

## [0.24.0](https://github.com/suzworx/flywheel/compare/v0.23.1...v0.24.0) (2026-09-25)


### Features

* flywheel lint warns when no gate runs the full suite or owns misses a changed package's importer tests ([#480](https://github.com/suzworx/flywheel/issues/480)) ([57ba178](https://github.com/suzworx/flywheel/commit/57ba178942e7f1343d0bd81b3c63db1296a84a19)), closes [#462](https://github.com/suzworx/flywheel/issues/462)


### Bug Fixes

* the attempt commit takes a correction delta's owns, and paths it leaves out are warned, recorded as uncommitted, and fail validate ([#484](https://github.com/suzworx/flywheel/issues/484)) ([40b0250](https://github.com/suzworx/flywheel/commit/40b0250ff407204b9e307043dfd13dcbcab7b5fe)), closes [#477](https://github.com/suzworx/flywheel/issues/477)
* the review fix loop sends only findings inside owns and stops with needs-owner, and review --fix takes --allow-overlap ([#482](https://github.com/suzworx/flywheel/issues/482)) ([0d52a39](https://github.com/suzworx/flywheel/commit/0d52a39b6b7a5828b9664d72b83c8c89d2587a2d))
* workers are told git is read-only, index writes included, and the guard's index refusal names a read-only whitespace check ([#483](https://github.com/suzworx/flywheel/issues/483)) ([3957eed](https://github.com/suzworx/flywheel/commit/3957eed74376e0a8c96614b4e38cc3a9dafc6454)), closes [#478](https://github.com/suzworx/flywheel/issues/478)

## [0.23.1](https://github.com/suzworx/flywheel/compare/v0.23.0...v0.23.1) (2026-09-25)


### Bug Fixes

* a single-model factory can staff an auditor, unknown config keys name the nearest key, and wrote sees every write ([#467](https://github.com/suzworx/flywheel/issues/467)) ([a412d34](https://github.com/suzworx/flywheel/commit/a412d343bf6a6214d1553f923af62835c3b8dac1)), closes [#463](https://github.com/suzworx/flywheel/issues/463)
* audit --release tells a stale clone from a missing tag ([#465](https://github.com/suzworx/flywheel/issues/465)) ([480378a](https://github.com/suzworx/flywheel/commit/480378ab15749e6887eca1ba79dd58cc30ee69fa)), closes [#451](https://github.com/suzworx/flywheel/issues/451)
* flywheel upgrade refuses while a run's lease is live ([#468](https://github.com/suzworx/flywheel/issues/468)) ([2f5aef8](https://github.com/suzworx/flywheel/commit/2f5aef819dbd77aae7803cf84d9fe29c8686a7cc)), closes [#461](https://github.com/suzworx/flywheel/issues/461)

## [0.23.0](https://github.com/suzworx/flywheel/compare/v0.22.0...v0.23.0) (2026-09-25)


### Features

* review observability — the verdict matrix on the floor, groups as groups, per-persona stats and calibration ([#453](https://github.com/suzworx/flywheel/issues/453)) ([f25dcfa](https://github.com/suzworx/flywheel/commit/f25dcfae658976ab45a927829bedcef7af7d5689)), closes [#420](https://github.com/suzworx/flywheel/issues/420)


### Bug Fixes

* snapshot each correction's delta at dispatch, and let a lead acknowledge a delta already lost ([#455](https://github.com/suzworx/flywheel/issues/455)) ([56b45df](https://github.com/suzworx/flywheel/commit/56b45dfb9ce03a34c1a6ef5a3c3c9ba439290178)), closes [#452](https://github.com/suzworx/flywheel/issues/452)

## [0.22.0](https://github.com/suzworx/flywheel/compare/v0.21.1...v0.22.0) (2026-09-25)


### Features

* flywheel audit --release checks a published release against what was merged ([#443](https://github.com/suzworx/flywheel/issues/443)) ([7156e13](https://github.com/suzworx/flywheel/commit/7156e13a5c4a4f629e120ecdd24724165b537f00)), closes [#420](https://github.com/suzworx/flywheel/issues/420)


### Bug Fixes

* git-write no longer charges a worker for a fetched tag or the guard tests' own refusals ([#447](https://github.com/suzworx/flywheel/issues/447)) ([49281b7](https://github.com/suzworx/flywheel/commit/49281b7580ddf199e76cd046433fbeb50657ca68)), closes [#442](https://github.com/suzworx/flywheel/issues/442)

## [0.21.1](https://github.com/suzworx/flywheel/compare/v0.21.0...v0.21.1) (2026-09-25)


### Bug Fixes

* a reordered ledger is named as a reorder, and an explained chain break can be acknowledged ([#438](https://github.com/suzworx/flywheel/issues/438)) ([5fbd9ca](https://github.com/suzworx/flywheel/commit/5fbd9ca8474f09d5fd76b988defff24d478a39db)), closes [#436](https://github.com/suzworx/flywheel/issues/436)

## [0.21.0](https://github.com/suzworx/flywheel/compare/v0.20.0...v0.21.0) (2026-09-25)


### Features

* flywheel recover and checkpoints resume the factory from any state ([#437](https://github.com/suzworx/flywheel/issues/437)) ([908eae9](https://github.com/suzworx/flywheel/commit/908eae9e908c01117c6fe07eee7244ec0794685a)), closes [#422](https://github.com/suzworx/flywheel/issues/422)
* group integration review validates units together and routes cross-unit defects back ([#435](https://github.com/suzworx/flywheel/issues/435)) ([6715577](https://github.com/suzworx/flywheel/commit/6715577d17fb012ba45c3bf61d3e495828647a47))
* run --worktree gets a setup hook and linked dependencies ([#432](https://github.com/suzworx/flywheel/issues/432)) ([990afc7](https://github.com/suzworx/flywheel/commit/990afc7904d67b70ecf746fee058f070fa36b7ce)), closes [#430](https://github.com/suzworx/flywheel/issues/430)


### Bug Fixes

* claude workers load no MCP servers unless their config lists them ([#434](https://github.com/suzworx/flywheel/issues/434)) ([8ff4c69](https://github.com/suzworx/flywheel/commit/8ff4c690e50c9206ffbeb4bbdd0888aba8306642)), closes [#425](https://github.com/suzworx/flywheel/issues/425)

## [0.20.0](https://github.com/suzworx/flywheel/compare/v0.19.0...v0.20.0) (2026-09-25)


### Features

* a review panel of dimension personas, and a verdict matrix a unit must complete ([#428](https://github.com/suzworx/flywheel/issues/428)) ([cec1e63](https://github.com/suzworx/flywheel/commit/cec1e634ea9d8b2d53c0edd2165087be936f0d57))
* detect a unit stacked on a squashed base, and flywheel rebase it ([#415](https://github.com/suzworx/flywheel/issues/415)) ([d8649fb](https://github.com/suzworx/flywheel/commit/d8649fb28793616e3827e2f2f3b084d3f6c3ba54)), closes [#414](https://github.com/suzworx/flywheel/issues/414)
* flywheel review calibrate measures the review agent against real external-review findings ([#424](https://github.com/suzworx/flywheel/issues/424)) ([a25be35](https://github.com/suzworx/flywheel/commit/a25be35ad25a90350b548172c824b4e59a69ff11))
* review rules and observability — no pass over an open blocker, a generated local thread, floor and stats ([#416](https://github.com/suzworx/flywheel/issues/416)) ([042d72b](https://github.com/suzworx/flywheel/commit/042d72b6a747c720438ea337e0c41b5bc4008cbc))
* use claude's rate_limit_event to pause dispatch before the limit hits ([#421](https://github.com/suzworx/flywheel/issues/421)) ([cece8e7](https://github.com/suzworx/flywheel/commit/cece8e7026e0fd60438761d40739488b5b3ed489)), closes [#417](https://github.com/suzworx/flywheel/issues/417)


### Bug Fixes

* deny every index and ref write at dispatch, and detect any that slip past the git guard ([#426](https://github.com/suzworx/flywheel/issues/426)) ([978ffe3](https://github.com/suzworx/flywheel/commit/978ffe3b48e1b3e7c0effefb71983608911742bb)), closes [#423](https://github.com/suzworx/flywheel/issues/423)
* the claude adapter passes the prompt on stdin, so a large diff or brief starts on Windows ([#429](https://github.com/suzworx/flywheel/issues/429)) ([dd0d2db](https://github.com/suzworx/flywheel/commit/dd0d2db284db290157bbe7330b62ea88ca794901)), closes [#427](https://github.com/suzworx/flywheel/issues/427)


### Documentation

* the flywheel-reviewer persona skill, and the review loop in the lead's skill ([#419](https://github.com/suzworx/flywheel/issues/419)) ([67f13a7](https://github.com/suzworx/flywheel/commit/67f13a7a066a038438b6025936d5f3cc1d31c8a9))

## [0.19.0](https://github.com/suzworx/flywheel/compare/v0.18.2...v0.19.0) (2026-09-24)


### Features

* a quiet gate waits for an idle host and holds dispatch while it runs ([#413](https://github.com/suzworx/flywheel/issues/413)) ([57882fa](https://github.com/suzworx/flywheel/commit/57882fa7f40739d9532000ed6400d195f502ad3f)), closes [#411](https://github.com/suzworx/flywheel/issues/411)
* an independent review agent reads a unit's diff and records findings ([#399](https://github.com/suzworx/flywheel/issues/399)) ([6cef732](https://github.com/suzworx/flywheel/commit/6cef732f103fcdafea6ab31d96574618d3f33596))
* flywheel commits each attempt on the unit's branch; workers never touch index or history ([#404](https://github.com/suzworx/flywheel/issues/404)) ([12d6682](https://github.com/suzworx/flywheel/commit/12d6682b00cf5e291dab98324cb2490feb80176a)), closes [#391](https://github.com/suzworx/flywheel/issues/391)
* flywheel wait and run --notify, so a finished unit always reaches the lead ([#403](https://github.com/suzworx/flywheel/issues/403)) ([f2dea2a](https://github.com/suzworx/flywheel/commit/f2dea2a0da338dbb03d62d2814335f4339ef976c)), closes [#393](https://github.com/suzworx/flywheel/issues/393)
* learnings carry a scope, and a journal line is a note, never a learning ([#412](https://github.com/suzworx/flywheel/issues/412)) ([21c555a](https://github.com/suzworx/flywheel/commit/21c555a6adbdad9e79a1b95d3fdbdad6622df348)), closes [#409](https://github.com/suzworx/flywheel/issues/409)
* owns supports negated entries so an exception is machine-checked ([#405](https://github.com/suzworx/flywheel/issues/405)) ([9d24f07](https://github.com/suzworx/flywheel/commit/9d24f07408c269112a0a9e04852ca1e62506bcab)), closes [#388](https://github.com/suzworx/flywheel/issues/388)
* the floor shows each unit's worktree and base; --worktree is the parallel default; corrections cite evidence ([#407](https://github.com/suzworx/flywheel/issues/407)) ([e11c4c0](https://github.com/suzworx/flywheel/commit/e11c4c08db1e5e45cbd7e9bfb036b0c1fa08659e)), closes [#394](https://github.com/suzworx/flywheel/issues/394)
* the review loop sends open findings back to the worker, who must answer each by id ([#410](https://github.com/suzworx/flywheel/issues/410)) ([d70417e](https://github.com/suzworx/flywheel/commit/d70417eb9e87a3841d2bd4f305cd9e87661fa887))


### Bug Fixes

* a flywheel command run inside a unit's worktree uses the main ledger ([#398](https://github.com/suzworx/flywheel/issues/398)) ([38cc486](https://github.com/suzworx/flywheel/commit/38cc486f6cafb9ba1fae7d1a022e696110163ce6)), closes [#395](https://github.com/suzworx/flywheel/issues/395)
* a missing flag in flywheel log prints the error and the fixed command, not the whole usage ([#397](https://github.com/suzworx/flywheel/issues/397)) ([e98e8c2](https://github.com/suzworx/flywheel/commit/e98e8c2ea584f8820ec73cf2470dafb6a6bfca0a)), closes [#392](https://github.com/suzworx/flywheel/issues/392)
* a worker that ends its session while its background job runs is abandoned-job, and is resumed ([#406](https://github.com/suzworx/flywheel/issues/406)) ([2c7d884](https://github.com/suzworx/flywheel/commit/2c7d884ef872605b39b3874e2f30809068ecaf10)), closes [#390](https://github.com/suzworx/flywheel/issues/390)
* an abandoned attempt is marked lost and never blocks dispatch ([#408](https://github.com/suzworx/flywheel/issues/408)) ([00894fd](https://github.com/suzworx/flywheel/commit/00894fdbf877ffe78703a7e948546d6bad111502)), closes [#402](https://github.com/suzworx/flywheel/issues/402)
* another unit's run --worktree worktree is attributed to that unit, not blamed on this one ([#396](https://github.com/suzworx/flywheel/issues/396)) ([b065b1f](https://github.com/suzworx/flywheel/commit/b065b1ffed758af3e6cefe7fc0e1af20adbd9cad)), closes [#386](https://github.com/suzworx/flywheel/issues/386)
* brief-drift advice names the step that takes effect on a dispatched attempt ([#401](https://github.com/suzworx/flywheel/issues/401)) ([3af035f](https://github.com/suzworx/flywheel/commit/3af035f822298c310c02e3bddb8ec3b39975547a)), closes [#387](https://github.com/suzworx/flywheel/issues/387)

## [0.18.2](https://github.com/suzworx/flywheel/compare/v0.18.1...v0.18.2) (2026-09-24)


### Bug Fixes

* a rate-limited model is paused until the reset, and the floor says until when ([#384](https://github.com/suzworx/flywheel/issues/384)) ([14f060f](https://github.com/suzworx/flywheel/commit/14f060fc235371c3c5fd1a5f810c092154f6645f)), closes [#383](https://github.com/suzworx/flywheel/issues/383)

## [0.18.1](https://github.com/suzworx/flywheel/compare/v0.18.0...v0.18.1) (2026-09-24)


### Bug Fixes

* a rate-limited worker is recorded as rate-limited and resumed after the reset ([#381](https://github.com/suzworx/flywheel/issues/381)) ([6861729](https://github.com/suzworx/flywheel/commit/68617290a140274dc76ba9f0909a3d7ac6e170ee)), closes [#380](https://github.com/suzworx/flywheel/issues/380)

## [0.18.0](https://github.com/suzworx/flywheel/compare/v0.17.0...v0.18.0) (2026-09-24)


### Features

* a circuit breaker stops dispatching to a model that keeps failing on provider errors ([#304](https://github.com/suzworx/flywheel/issues/304)) ([7ed0312](https://github.com/suzworx/flywheel/commit/7ed03124f902a9349a28b60f7f1c7d7d67667330))
* a codex adapter dispatches OpenAI Codex CLI workers through codex exec --json ([#312](https://github.com/suzworx/flywheel/issues/312)) ([3ff377f](https://github.com/suzworx/flywheel/commit/3ff377f81834e521ca85d698914bc7e23ac8a481))
* a git guard on the worker's PATH refuses history-writing git commands, whatever the adapter ([#325](https://github.com/suzworx/flywheel/issues/325)) ([413366a](https://github.com/suzworx/flywheel/commit/413366ad1c7038be461f4ef9417aebb32504471b))
* a passing flywheel doctor --record probe closes a model's breaker ([#334](https://github.com/suzworx/flywheel/issues/334)) ([8665c57](https://github.com/suzworx/flywheel/commit/8665c571c32a20da0daf4202c2f97333dd412a90))
* a standard-library terminal layer for the interactive factory, and live factory on Windows ([#341](https://github.com/suzworx/flywheel/issues/341)) ([d4239b9](https://github.com/suzworx/flywheel/commit/d4239b9b4c3dfd0a8297f7577ab5f3efc0180200))
* a tamper-evident event log — a hash chain checked by flywheel verify --log ([#299](https://github.com/suzworx/flywheel/issues/299)) ([7af5f48](https://github.com/suzworx/flywheel/commit/7af5f48c53d484a42fcf59631e2952e8f0a99986))
* a token budget and a per-model dispatch rate limit ([#329](https://github.com/suzworx/flywheel/issues/329)) ([ad7105b](https://github.com/suzworx/flywheel/commit/ad7105b93ab3c16c8bde7658a30932434af7b8c2))
* an approved fallback takes over while the default model's breaker is open ([#321](https://github.com/suzworx/flywheel/issues/321)) ([7e4c698](https://github.com/suzworx/flywheel/commit/7e4c698b211f406114122dcbb89de8272335c86c))
* claim-edit --worktree attributes a sibling worktree's edit to another session ([#377](https://github.com/suzworx/flywheel/issues/377)) ([37dfc79](https://github.com/suzworx/flywheel/commit/37dfc79715e04391f2eafba50255876bc52556d3)), closes [#362](https://github.com/suzworx/flywheel/issues/362)
* flywheel attest accepts a gate reading measured outside flywheel ([#378](https://github.com/suzworx/flywheel/issues/378)) ([b6bd3a6](https://github.com/suzworx/flywheel/commit/b6bd3a6c5ee64f5394de9756973759571dc17865)), closes [#367](https://github.com/suzworx/flywheel/issues/367)
* flywheel audit --sample and --first-article select which units to audit ([#309](https://github.com/suzworx/flywheel/issues/309)) ([3915fbd](https://github.com/suzworx/flywheel/commit/3915fbd67224910b2ce71f09bac2b57a09a6d4c8))
* flywheel audit --wave audits every passed, unaudited unit in the ledger ([#323](https://github.com/suzworx/flywheel/issues/323)) ([4e9650a](https://github.com/suzworx/flywheel/commit/4e9650aa885ee19ef6bc6a345e1d8b48d1314354))
* flywheel audit re-measures a unit independently and records audited ([#301](https://github.com/suzworx/flywheel/issues/301)) ([ae96bd9](https://github.com/suzworx/flywheel/commit/ae96bd9948b8117866afb2865eb7ec15fdde9684))
* flywheel context --role gives each role only its own open work ([#302](https://github.com/suzworx/flywheel/issues/302)) ([0564785](https://github.com/suzworx/flywheel/commit/0564785cf24b14262e4f10f47cfd83572f36d6ee))
* flywheel context gives a joining agent the factory's state in one read ([#297](https://github.com/suzworx/flywheel/issues/297)) ([6b9e2c3](https://github.com/suzworx/flywheel/commit/6b9e2c3bf613b8f6d59349e51503d57deb646a9a))
* flywheel doctor --worker checks a local model's endpoint directly ([#330](https://github.com/suzworx/flywheel/issues/330)) ([4551f8f](https://github.com/suzworx/flywheel/commit/4551f8fb4131a861e0094732e2cc0506c20566e6))
* flywheel explain tells one unit's whole story from the ledger ([#283](https://github.com/suzworx/flywheel/issues/283)) ([34c90c3](https://github.com/suzworx/flywheel/commit/34c90c33719196d780e7da81c50268d7c5efcc59))
* flywheel factory is interactive in a terminal — k9s-style views, filter, drill-down, a lines view ([#346](https://github.com/suzworx/flywheel/issues/346)) ([c1d7781](https://github.com/suzworx/flywheel/commit/c1d7781e329960470f8d1bbc6835febbac70282f))
* flywheel gate exits 6 while work is left unjudged ([#291](https://github.com/suzworx/flywheel/issues/291)) ([38e8579](https://github.com/suzworx/flywheel/commit/38e8579bdec58ef6c3166006d2f726c279ee4487))
* flywheel init --ci writes a flywheel-audit job that verifies the records on every PR ([#315](https://github.com/suzworx/flywheel/issues/315)) ([db13d3b](https://github.com/suzworx/flywheel/commit/db13d3be0532e4560fc200387869ff608d3af3fa))
* flywheel init --git-hooks enforces a Flywheel-Task trailer and verifies units on push ([#308](https://github.com/suzworx/flywheel/issues/308)) ([89683f5](https://github.com/suzworx/flywheel/commit/89683f51829c72aab639ed3e10fecc547ac0ef1e))
* flywheel init --local points OpenCode workers at a local model, offline ([#327](https://github.com/suzworx/flywheel/issues/327)) ([ac498b1](https://github.com/suzworx/flywheel/commit/ac498b1d87e6eda9c3c3e23634dd917b1c082d51))
* flywheel init ends with a factory summary ([#328](https://github.com/suzworx/flywheel/issues/328)) ([0764bfa](https://github.com/suzworx/flywheel/commit/0764bfa15276cf2e3484b72746d8d53b1017c809))
* flywheel land --merge lands a unit from its worktree through a local queue ([#345](https://github.com/suzworx/flywheel/issues/345)) ([d041b78](https://github.com/suzworx/flywheel/commit/d041b7894e42e0a51e20fb7bba0ab60c4e1ae642))
* flywheel log --shard switches a repository to the sharded event log ([#47](https://github.com/suzworx/flywheel/issues/47), unit 4) ([#351](https://github.com/suzworx/flywheel/issues/351)) ([6431d4c](https://github.com/suzworx/flywheel/commit/6431d4cc111a67e16a3830d5671664d5f1152bcc))
* flywheel next holds dispatches while the budget is spent or the model's breaker is open ([#311](https://github.com/suzworx/flywheel/issues/311)) ([ef8491e](https://github.com/suzworx/flywheel/commit/ef8491e5418f6868890462f5dde79bbd48db89c9))
* flywheel run --increment N dispatches one increment of a brief as a fresh session ([#295](https://github.com/suzworx/flywheel/issues/295)) ([b7b4353](https://github.com/suzworx/flywheel/commit/b7b4353d3ba9280f53a2712266f9c7f0dd84b00a))
* flywheel run --worktree runs each task in its own git worktree on branch fw/&lt;task&gt; ([#333](https://github.com/suzworx/flywheel/issues/333)) ([bd25089](https://github.com/suzworx/flywheel/commit/bd25089958447b5818d2029f6bc3fd8f9816a758))
* flywheel run flags a worker that wrote git history, whatever its adapter (git-write) ([#318](https://github.com/suzworx/flywheel/issues/318)) ([94216f3](https://github.com/suzworx/flywheel/commit/94216f30096205ed53edc78628482a13f05fda62))
* flywheel supervise measures every finished unit nobody has measured yet ([#298](https://github.com/suzworx/flywheel/issues/298)) ([48caa6e](https://github.com/suzworx/flywheel/commit/48caa6e1223188cddd8494f81a40a837f6e250ca))
* flywheel watch streams the factory's events as readable lines ([#305](https://github.com/suzworx/flywheel/issues/305)) ([51e21be](https://github.com/suzworx/flywheel/commit/51e21be40c8fb6c80e632200d35bf2875d4be66d))
* init --hooks installs a Claude Code Stop hook that runs flywheel gate ([#296](https://github.com/suzworx/flywheel/issues/296)) ([1e1fb25](https://github.com/suzworx/flywheel/commit/1e1fb2554c0c0efac8cee3614f48b2c154350de4))
* land a hand-verified unit on a recorded exception ([#277](https://github.com/suzworx/flywheel/issues/277)) ([248c6aa](https://github.com/suzworx/flywheel/commit/248c6aafeefda22d17c62ad36bfbdb99ca1406e6))
* land refuses while the task has untriaged signals, unless --allow-untriaged records why ([#287](https://github.com/suzworx/flywheel/issues/287)) ([24611e1](https://github.com/suzworx/flywheel/commit/24611e127e53d7ef081374cc71409a41741249f7))
* make go install work by declaring the real module path ([#273](https://github.com/suzworx/flywheel/issues/273)) ([863ab73](https://github.com/suzworx/flywheel/commit/863ab7394a98511eee5c2b62cf840f382e686e3d))
* measure spend against a frontier-only baseline in flywheel stats ([#292](https://github.com/suzworx/flywheel/issues/292)) ([98401f4](https://github.com/suzworx/flywheel/commit/98401f4f9874ecefc1f30798791d994395152e00))
* product lines — config lines, a brief's line:, and run staffing a unit from its line ([#340](https://github.com/suzworx/flywheel/issues/340)) ([59e00b0](https://github.com/suzworx/flywheel/commit/59e00b0d90b3f85ce406161a0e306874264bbd08))
* read a sharded event log — per-task shards merged in a deterministic order ([#47](https://github.com/suzworx/flywheel/issues/47), unit 1) ([#347](https://github.com/suzworx/flywheel/issues/347)) ([b7a9c4e](https://github.com/suzworx/flywheel/commit/b7a9c4eac649f052274e38c9a9a3a37552504bfe))
* record the commands a worker ran, and name the gates it never ran ([#379](https://github.com/suzworx/flywheel/issues/379)) ([d260286](https://github.com/suzworx/flywheel/commit/d2602866b00e135f540678748cac61843161e481)), closes [#365](https://github.com/suzworx/flywheel/issues/365)
* seal the legacy log on migration and verify every shard's chain ([#47](https://github.com/suzworx/flywheel/issues/47), unit 2b) ([#349](https://github.com/suzworx/flywheel/issues/349)) ([cb9dda1](https://github.com/suzworx/flywheel/commit/cb9dda1f5bdd4812fef88a08d9d68c50bcce5607))
* stations — where each unit stands on its production line ([#358](https://github.com/suzworx/flywheel/issues/358)) ([fdd9651](https://github.com/suzworx/flywheel/commit/fdd965195fae3090bb85a6ab692a448529a78646))
* supervise re-measures a passed unit whose owned files changed after its reading ([#303](https://github.com/suzworx/flywheel/issues/303)) ([d3a1e60](https://github.com/suzworx/flywheel/commit/d3a1e6057bc9632f479a9ba1450f1bb698f591e6))
* T7 — flywheel land refuses a unit until its worker line's first article is audited conforming ([#317](https://github.com/suzworx/flywheel/issues/317)) ([f92c6ea](https://github.com/suzworx/flywheel/commit/f92c6eaa7e8823f4c51852b5208dbd54c7ca1701))
* tail and watch a sharded log incrementally, with a process read cache ([#47](https://github.com/suzworx/flywheel/issues/47), unit 3) ([#350](https://github.com/suzworx/flywheel/issues/350)) ([199b364](https://github.com/suzworx/flywheel/commit/199b364fcf82c9f81ac042f68af47a9b54d8be98))
* the factory floor by product line — each unit's line, a lines section and a LINE column ([#69](https://github.com/suzworx/flywheel/issues/69)) ([#342](https://github.com/suzworx/flywheel/issues/342)) ([252d1d2](https://github.com/suzworx/flywheel/commit/252d1d2297a396a657ec9fbe9939735f0773ac39))
* the factory's staffing in config — lead, inspector, auditor, with the independence rule checked ([#354](https://github.com/suzworx/flywheel/issues/354)) ([a4fb86b](https://github.com/suzworx/flywheel/commit/a4fb86b8d2f1ab7121cb5cadff11603c7a900bf1))
* the handoff carries untriaged signals forward to the next head ([#294](https://github.com/suzworx/flywheel/issues/294)) ([7398c7f](https://github.com/suzworx/flywheel/commit/7398c7f58b0e63042e348be92bd10e1d5434b265))
* the k9s-style factory model — views, cursor, command bar, filter, drill-down ([#344](https://github.com/suzworx/flywheel/issues/344)) ([4f49fb3](https://github.com/suzworx/flywheel/commit/4f49fb36ad83b45a12f9bdee6fe8c5b3a84ee91e))
* the live floor shows the configured roles, and a floor that disagrees raises an andon ([#357](https://github.com/suzworx/flywheel/issues/357)) ([2cfb03b](https://github.com/suzworx/flywheel/commit/2cfb03b7efe393fd752540e5632c98efdd8fb14a))
* verify a pass measured in an external workdir, and report inconclusive ([#270](https://github.com/suzworx/flywheel/issues/270)) ([e7d80d6](https://github.com/suzworx/flywheel/commit/e7d80d68c3bb4dae05544d28fbc3e4b712ee9873))
* write a sharded event log — routing, stamping and a chain per shard ([#47](https://github.com/suzworx/flywheel/issues/47), unit 2a) ([#348](https://github.com/suzworx/flywheel/issues/348)) ([0276f5a](https://github.com/suzworx/flywheel/commit/0276f5a4aca363c04b5fb68a94a9827506a33093))


### Bug Fixes

* a sibling worktree's edits belong to any dispatched unit there that has not landed ([#282](https://github.com/suzworx/flywheel/issues/282)) ([64b776d](https://github.com/suzworx/flywheel/commit/64b776de6ce84af69399076fe8206d41374639a2))
* a sibling worktree's own lead claims excuse its changed paths in the owns check ([#343](https://github.com/suzworx/flywheel/issues/343)) ([ab9d69e](https://github.com/suzworx/flywheel/commit/ab9d69ef799aefdbeadf818d77844cb096352887))
* a worker that stops without writing, or on a permission denial, is not done ([#375](https://github.com/suzworx/flywheel/issues/375)) ([73c15c9](https://github.com/suzworx/flywheel/commit/73c15c9f91b7c473bb762235d20ae50a4ce963da)), closes [#364](https://github.com/suzworx/flywheel/issues/364)
* an inconclusive gate names the in-flight unit that owns the blocking files ([#376](https://github.com/suzworx/flywheel/issues/376)) ([2dd2bab](https://github.com/suzworx/flywheel/commit/2dd2bab100add13dc8b58e527a517f037c23f82f))
* an owns amendment after a fresh dispatch takes effect, and a narrowing is refused ([#285](https://github.com/suzworx/flywheel/issues/285)) ([02ced2e](https://github.com/suzworx/flywheel/commit/02ced2e3db77bbc367a5159de44925587c890c76))
* claude workers get the PLAN rule as a system prompt ([#371](https://github.com/suzworx/flywheel/issues/371)) ([c5e5c13](https://github.com/suzworx/flywheel/commit/c5e5c133123f3bd0eb5895c0ca6ec5844ae7fd04))
* confine the claude worker to its worktree, and flag a write outside it ([#359](https://github.com/suzworx/flywheel/issues/359)) ([#370](https://github.com/suzworx/flywheel/issues/370)) ([210afbe](https://github.com/suzworx/flywheel/commit/210afbebe97c855a3996a30368f61fa8a661c541))
* detect a worker's plan when it is markdown-formatted or preceded by prose ([#288](https://github.com/suzworx/flywheel/issues/288)) ([cd0d8f3](https://github.com/suzworx/flywheel/commit/cd0d8f3bbeff26265f65425b4976a963371da599))
* enforce limits.per_host and the wave budget, which were parsed and never read ([#293](https://github.com/suzworx/flywheel/issues/293)) ([db181f3](https://github.com/suzworx/flywheel/commit/db181f3092fdd328e903889b088889905fb64bff))
* feedback reports the real untriaged signals ([#279](https://github.com/suzworx/flywheel/issues/279)) ([adba847](https://github.com/suzworx/flywheel/commit/adba8474ff0cbd202d2d877cb11e969aea247f1e))
* flywheel next waits a task whose owns overlap one in flight or one it already chose ([#326](https://github.com/suzworx/flywheel/issues/326)) ([a5e56a5](https://github.com/suzworx/flywheel/commit/a5e56a5b372d1cda207fb9a95ffbdcc57166be9a))
* git-write needs a worker write the guard saw, not just a moved HEAD ([#361](https://github.com/suzworx/flywheel/issues/361)) ([#373](https://github.com/suzworx/flywheel/issues/373)) ([7efd0eb](https://github.com/suzworx/flywheel/commit/7efd0eb9cfe4d3d79943618d8b951926ad0f0f1b))
* needs: none means no dependency, and needs: takes a comma list ([#310](https://github.com/suzworx/flywheel/issues/310)) ([e8c100c](https://github.com/suzworx/flywheel/commit/e8c100c3688bbdbe93f96e4274f03201a15ed89d))
* planned and amended keep the planner's identity and goal link; review records the reviewer's model ([#280](https://github.com/suzworx/flywheel/issues/280)) ([3e87c47](https://github.com/suzworx/flywheel/commit/3e87c47db0ce3370fec3eec98e7c650e5bd48992))
* record the claude adapter's token usage from the result line ([#290](https://github.com/suzworx/flywheel/issues/290)) ([35ebaa9](https://github.com/suzworx/flywheel/commit/35ebaa9f4a028197564bff2312be12cfc8b536ee))
* refuse an amendment that cannot change what is measured ([#274](https://github.com/suzworx/flywheel/issues/274)) ([dbaa1bd](https://github.com/suzworx/flywheel/commit/dbaa1bdca16866f8a09a0aefd5f70d2c09f8482c))
* supervise re-measures a failed unit once its owned files change ([#320](https://github.com/suzworx/flywheel/issues/320)) ([a5caab3](https://github.com/suzworx/flywheel/commit/a5caab30663dea4a4b481ee6ac0d6c171fc7ae3b))
* the owns check counts a unit's committed changes since its dispatch, not only uncommitted ones ([#338](https://github.com/suzworx/flywheel/issues/338)) ([8f326e5](https://github.com/suzworx/flywheel/commit/8f326e5ea60c1fb45d5a600c7b24e296e0abc15d))
* validate names owned files git will never commit ([#363](https://github.com/suzworx/flywheel/issues/363)) ([#374](https://github.com/suzworx/flywheel/issues/374)) ([b9bd964](https://github.com/suzworx/flywheel/commit/b9bd964130ce084ba948abf4e5b669e352860635))
* warn when a re-plan cannot change a dispatched attempt's gates; lint backticks in gates ([#366](https://github.com/suzworx/flywheel/issues/366)) ([#372](https://github.com/suzworx/flywheel/issues/372)) ([9384d01](https://github.com/suzworx/flywheel/commit/9384d01924ec257da5097d3a47ccb0ce427e3ac1))


### Documentation

* HUMAN.md walks a person through leading the agents from the terminal ([#337](https://github.com/suzworx/flywheel/issues/337)) ([66f6ff7](https://github.com/suzworx/flywheel/commit/66f6ff7812856ce72e9862c3f3a9b15ee65650c2))
* planner gates for units that write prose about the codebase ([#368](https://github.com/suzworx/flywheel/issues/368)) ([#369](https://github.com/suzworx/flywheel/issues/369)) ([d436840](https://github.com/suzworx/flywheel/commit/d43684038db3796939d18398629ab8b6c3648b0f))
* README describes the factory as it is — agent CLIs, audit, watch, measured unit cost ([#313](https://github.com/suzworx/flywheel/issues/313)) ([c8320ce](https://github.com/suzworx/flywheel/commit/c8320ceeb71f1ccf925b33435190c5177e4ae95c))

## [0.17.0](https://github.com/suzworx/flywheel/compare/v0.16.0...v0.17.0) (2026-09-17)


### Features

* record the planner on planned, and the tree on landed ([#269](https://github.com/suzworx/flywheel/issues/269)) ([56067de](https://github.com/suzworx/flywheel/commit/56067de477ac77b1824db9fbcedb65c306a42c70))
* warn at dispatch when in-flight units share a gate ([#268](https://github.com/suzworx/flywheel/issues/268)) ([54339df](https://github.com/suzworx/flywheel/commit/54339df1c9cbf147a5a580a8c61175f7debb3a3e))


### Bug Fixes

* lint says how to declare an owns: path the unit creates ([#266](https://github.com/suzworx/flywheel/issues/266)) ([d7834ec](https://github.com/suzworx/flywheel/commit/d7834ec642f2669ca22429bc4d6d7ee690a02a7f))

## [0.16.0](https://github.com/suzworx/flywheel/compare/v0.15.0...v0.16.0) (2026-09-17)


### Features

* serialise the feedback mutation, and add flywheel feedback regen ([#264](https://github.com/suzworx/flywheel/issues/264)) ([52d98af](https://github.com/suzworx/flywheel/commit/52d98af92d69ffb2a5060754f77db70227b772fc))


### Bug Fixes

* record the parsed brief header in the ledger ([#263](https://github.com/suzworx/flywheel/issues/263)) ([f8b6eb2](https://github.com/suzworx/flywheel/commit/f8b6eb211c1a035006c3a1a95bae6e489f193457))

## [0.15.0](https://github.com/suzworx/flywheel/compare/v0.14.0...v0.15.0) (2026-09-17)


### Features

* enforce exclusive: at dispatch — it was parsed and never read ([#232](https://github.com/suzworx/flywheel/issues/232)) ([3a8691b](https://github.com/suzworx/flywheel/commit/3a8691bdeb1c25e6438b222edd0499950be14f01)), closes [#220](https://github.com/suzworx/flywheel/issues/220)
* flywheel claim-edit, so a lead's mid-wave edit stops stranding units ([#256](https://github.com/suzworx/flywheel/issues/256)) ([cedcc14](https://github.com/suzworx/flywheel/commit/cedcc14899fceda16669952bb5aa849c759b982e))
* flywheel feedback export and submit, with consent and an offline outbox ([#226](https://github.com/suzworx/flywheel/issues/226)) ([afddfc6](https://github.com/suzworx/flywheel/commit/afddfc6ec4de367b35cd2a6ca8a4b86ba7714f28)), closes [#40](https://github.com/suzworx/flywheel/issues/40)
* inspect accepts a reading whose tree differs only outside the unit's owns ([#234](https://github.com/suzworx/flywheel/issues/234)) ([7beb1c3](https://github.com/suzworx/flywheel/commit/7beb1c327794569a167d8d5e3aeeccedbed27de7)), closes [#218](https://github.com/suzworx/flywheel/issues/218)
* record a signal event alongside the conditions already detected ([#224](https://github.com/suzworx/flywheel/issues/224)) ([7b52e4d](https://github.com/suzworx/flywheel/commit/7b52e4d1686f6113aa550cda30bfa974a1cb12c6)), closes [#37](https://github.com/suzworx/flywheel/issues/37)
* record the commit each gate reading was taken at ([#236](https://github.com/suzworx/flywheel/issues/236)) ([3625a17](https://github.com/suzworx/flywheel/commit/3625a17b9e882699a3cf6d921e8ef31f51369c91)), closes [#196](https://github.com/suzworx/flywheel/issues/196)


### Bug Fixes

* bind the learnings ownership check to the file it overwrites or deletes ([#245](https://github.com/suzworx/flywheel/issues/245)) ([6b109fa](https://github.com/suzworx/flywheel/commit/6b109faeb43a8770a038f14ce02151ee2648cf43))
* check learnings ownership at the rename, and never duplicate on a failed render ([#257](https://github.com/suzworx/flywheel/issues/257)) ([9e58f7c](https://github.com/suzworx/flywheel/commit/9e58f7c7b5980d52bc462ee40d724ab727ad602b))
* generate learnings.md inside .flywheel/, and remove the stray root copy ([#233](https://github.com/suzworx/flywheel/issues/233)) ([f656dc4](https://github.com/suzworx/flywheel/commit/f656dc478e62a1bed08910e81b5b0c25c2d2f159)), closes [#221](https://github.com/suzworx/flywheel/issues/221)
* judge each inspected pass against the gate set in force at the time ([#255](https://github.com/suzworx/flywheel/issues/255)) ([6a6e1f6](https://github.com/suzworx/flywheel/commit/6a6e1f6335ac79ee368685bd2a9fba5eeb2c7afa))
* never overwrite or delete a learnings.md flywheel did not generate ([#237](https://github.com/suzworx/flywheel/issues/237)) ([1767b57](https://github.com/suzworx/flywheel/commit/1767b5799699342ccd1b68982748a7e6a910d94a))
* record the tree inspect measured, not a second hash taken later ([#247](https://github.com/suzworx/flywheel/issues/247)) ([35c8e60](https://github.com/suzworx/flywheel/commit/35c8e6074a21ef6c53014fb1a790e453551fc5ab))
* resolve HEAD at each gauge reading, not once per validation pass ([#246](https://github.com/suzworx/flywheel/issues/246)) ([1b9c6b9](https://github.com/suzworx/flywheel/commit/1b9c6b942671f9fa2654964f4e257db115c59834))
* serialise dispatch, and carry exclusive: through correction deltas ([#248](https://github.com/suzworx/flywheel/issues/248)) ([dea7fe5](https://github.com/suzworx/flywheel/commit/dea7fe5331febfa51a683b2543585cced2d0a236))


### Documentation

* four planner rules from field reports, and one worker rule ([#235](https://github.com/suzworx/flywheel/issues/235)) ([8b98d2c](https://github.com/suzworx/flywheel/commit/8b98d2c5b9a1cd29d0d2376ba6f663004df402ea)), closes [#222](https://github.com/suzworx/flywheel/issues/222) [#229](https://github.com/suzworx/flywheel/issues/229) [#230](https://github.com/suzworx/flywheel/issues/230) [#231](https://github.com/suzworx/flywheel/issues/231)
* make the install steps actually install, and show the page without JS ([#250](https://github.com/suzworx/flywheel/issues/250)) ([38a3c43](https://github.com/suzworx/flywheel/commit/38a3c4327692d1600478f7a083ff3dae43d66852))
* planner and inspector rules for reachability — routed is not reachable ([#227](https://github.com/suzworx/flywheel/issues/227)) ([0b549eb](https://github.com/suzworx/flywheel/commit/0b549eb5a3df397911d357bb2893c236824e0e41)), closes [#197](https://github.com/suzworx/flywheel/issues/197)
* redesign the landing page, and finally show the tool ([#238](https://github.com/suzworx/flywheel/issues/238)) ([2457ea2](https://github.com/suzworx/flywheel/commit/2457ea24bea9774063e9a3d6ab0c4a87666852e1))

## [0.14.0](https://github.com/suzworx/flywheel/compare/v0.13.0...v0.14.0) (2026-09-17)


### Features

* record a lead-implemented unit as an event, not as a story ([#216](https://github.com/suzworx/flywheel/issues/216)) ([cc913b8](https://github.com/suzworx/flywheel/commit/cc913b8e22dc03d9eadf08c5a211729a86dfca53)), closes [#198](https://github.com/suzworx/flywheel/issues/198)
* warn at dispatch when a brief has drifted from the hash last dispatched ([#215](https://github.com/suzworx/flywheel/issues/215)) ([469009e](https://github.com/suzworx/flywheel/commit/469009e260eddf1c4a584ecbe91a48af6289ebde)), closes [#135](https://github.com/suzworx/flywheel/issues/135)


### Bug Fixes

* give a claude worker the toolchain, without giving it git writes ([#214](https://github.com/suzworx/flywheel/issues/214)) ([e8af57f](https://github.com/suzworx/flywheel/commit/e8af57fec3b276932f3739fa623ed576b1198e64)), closes [#192](https://github.com/suzworx/flywheel/issues/192)


### Documentation

* link the quickstart from the site, which had no way into it ([#212](https://github.com/suzworx/flywheel/issues/212)) ([b6e38a1](https://github.com/suzworx/flywheel/commit/b6e38a10d28114fa3678c64cf0493281a1d76277))

## [0.13.0](https://github.com/suzworx/flywheel/compare/v0.12.0...v0.13.0) (2026-09-16)


### Features

* attribute another worktree's own in-flight work instead of blaming this unit ([#209](https://github.com/suzworx/flywheel/issues/209)) ([7beea89](https://github.com/suzworx/flywheel/commit/7beea89292dedf73ee112b54a3757866b12f156c)), closes [#200](https://github.com/suzworx/flywheel/issues/200)


### Documentation

* add a quickstart and a concepts page ([#211](https://github.com/suzworx/flywheel/issues/211)) ([b199862](https://github.com/suzworx/flywheel/commit/b199862a426a458026aa20f3cd82bb470b31cb5a))

## [0.12.0](https://github.com/suzworx/flywheel/compare/v0.11.0...v0.12.0) (2026-09-16)


### Features

* add flywheel upgrade, a self-update with checksum verification ([#205](https://github.com/suzworx/flywheel/issues/205)) ([937ed95](https://github.com/suzworx/flywheel/commit/937ed95fc61ab8c5f4d802737f725d498d9fcf75)), closes [#201](https://github.com/suzworx/flywheel/issues/201)
* record each changed file's shape in the readings, so a truncated document is visible ([#206](https://github.com/suzworx/flywheel/issues/206)) ([58ba50d](https://github.com/suzworx/flywheel/commit/58ba50d58073f042dfedeafedb7eecad03d04048))
* refuse an owns collision with a running unit at dispatch ([#204](https://github.com/suzworx/flywheel/issues/204)) ([454c11c](https://github.com/suzworx/flywheel/commit/454c11c3d66fee246f001a1f5e0a90cc9e17adf9)), closes [#164](https://github.com/suzworx/flywheel/issues/164)


### Documentation

* add the flywheel mark, and a GitHub Pages landing page ([#202](https://github.com/suzworx/flywheel/issues/202)) ([16798e1](https://github.com/suzworx/flywheel/commit/16798e139eea0a804bdc989c9ab984d840271137))
* refresh the terminal screenshots and link the docs site ([#207](https://github.com/suzworx/flywheel/issues/207)) ([c432b18](https://github.com/suzworx/flywheel/commit/c432b18168e76b8f280cf8f77dff61c73f21688b))
* say what is deterministic, what is not, and what that guarantees ([#208](https://github.com/suzworx/flywheel/issues/208)) ([ec61b2b](https://github.com/suzworx/flywheel/commit/ec61b2be334dbafa2d7cd296ce4dd505475713d5))

## [0.11.0](https://github.com/suzworx/flywheel/compare/v0.10.0...v0.11.0) (2026-09-16)


### Features

* add live-gate:, a gate that runs only in the lead's verification pass ([#191](https://github.com/suzworx/flywheel/issues/191)) ([4861685](https://github.com/suzworx/flywheel/commit/4861685)), closes [#152](https://github.com/suzworx/flywheel/issues/152)
* add flywheel doctor, and gate a resumed model switch on approved fallbacks ([#190](https://github.com/suzworx/flywheel/issues/190)) ([e2794ea](https://github.com/suzworx/flywheel/commit/e2794eaad0b379100171370529cef01a82c6811a)), closes [#23](https://github.com/suzworx/flywheel/issues/23)
* add flywheel feedback: add, list, dismiss, and a generated learnings.md ([#195](https://github.com/suzworx/flywheel/issues/195)) ([dd7e1cd](https://github.com/suzworx/flywheel/commit/dd7e1cd54713c58247a7168a1164e7e2d62c6704))
* record a reviewer's domain checklist on the reviewed event ([#184](https://github.com/suzworx/flywheel/issues/184)) ([c394358](https://github.com/suzworx/flywheel/commit/c3943580fe88e64d88f0cecd6df00e35f0c32250)), closes [#32](https://github.com/suzworx/flywheel/issues/32)


### Bug Fixes

* a failed claude run is not a clean stop, and --resume now resumes ([#194](https://github.com/suzworx/flywheel/issues/194)) ([d88b9f9](https://github.com/suzworx/flywheel/commit/d88b9f9bfd6bbb932aa72007807664bfc0e48d9a)), closes [#188](https://github.com/suzworx/flywheel/issues/188) [#189](https://github.com/suzworx/flywheel/issues/189)
* count a claude worker's model turns, so the andon works on that adapter ([#199](https://github.com/suzworx/flywheel/issues/199)) ([05b8dcd](https://github.com/suzworx/flywheel/commit/05b8dcd6ad26f8ee5c6236972a40106edfba8ea9)), closes [#187](https://github.com/suzworx/flywheel/issues/187)
* stop blaming another worktree's generated flywheel.md on a unit ([#193](https://github.com/suzworx/flywheel/issues/193)) ([fec4e50](https://github.com/suzworx/flywheel/commit/fec4e50ff79e1bd1078fcb42aa08d4764f853ecf)), closes [#186](https://github.com/suzworx/flywheel/issues/186)

## [0.10.0](https://github.com/suzworx/flywheel/compare/v0.9.0...v0.10.0) (2026-09-16)


### Features

* carry declared machine state into an isolated workdir ([#182](https://github.com/suzworx/flywheel/issues/182)) ([b38acc8](https://github.com/suzworx/flywheel/commit/b38acc809d550d4607308f74cffe80842a948782))
* record the files an attempt wrote, and name them when it fails ([#180](https://github.com/suzworx/flywheel/issues/180)) ([9fa4533](https://github.com/suzworx/flywheel/commit/9fa453353314aaed252c913ddda4779db9f1616b))


### Documentation

* say exactly what is verified about the claude adapter ([#183](https://github.com/suzworx/flywheel/issues/183)) ([27d61b8](https://github.com/suzworx/flywheel/commit/27d61b861781634e30ac809a04822a10a68fd5c7))

## [0.9.0](https://github.com/suzworx/flywheel/compare/v0.8.0...v0.9.0) (2026-09-16)


### Features

* a Claude worker adapter, and dispatch for every subprocess adapter ([#168](https://github.com/suzworx/flywheel/issues/168)) ([cf2bee2](https://github.com/suzworx/flywheel/commit/cf2bee2bd22835618065a3b1698bffcb003a9df0))
* attribute a changed path to the in-flight unit that owns it ([#173](https://github.com/suzworx/flywheel/issues/173)) ([ee9befd](https://github.com/suzworx/flywheel/commit/ee9befd6080966451a3dc9d4f7691562e7b78895))
* flywheel claim, release and claims — two leads on one repo ([#171](https://github.com/suzworx/flywheel/issues/171)) ([40cc015](https://github.com/suzworx/flywheel/commit/40cc015cedcae35a7e61550eabc300b5ad83f93c))
* flywheel review runs a unit's gates and owns check in an isolated worktree ([#178](https://github.com/suzworx/flywheel/issues/178)) ([0e150d9](https://github.com/suzworx/flywheel/commit/0e150d98bfc6c3d253d91a55eb25de66fdcea03b))
* load the worker rules on every run ([#174](https://github.com/suzworx/flywheel/issues/174)) ([6e2b423](https://github.com/suzworx/flywheel/commit/6e2b423b094c84cd5474120cd8d44ba73da60dab))
* planned and amended events record the brief's owns and needs ([#175](https://github.com/suzworx/flywheel/issues/175)) ([b1986f9](https://github.com/suzworx/flywheel/commit/b1986f9a5fbb1da8068bf0c7d3922e7286dd6639))
* raise the andon for a run that reads without writing and states no plan ([#179](https://github.com/suzworx/flywheel/issues/179)) ([72822b1](https://github.com/suzworx/flywheel/commit/72822b159677bd14d07477aec724a56b01fd90e9))
* report a gate failure caused entirely outside owns as inconclusive ([#166](https://github.com/suzworx/flywheel/issues/166)) ([a928a64](https://github.com/suzworx/flywheel/commit/a928a6441d2e76facee4d4d2f2e349e62eb400ec))


### Bug Fixes

* a fresh dispatch is never a correction, whatever the prompt path says ([#170](https://github.com/suzworx/flywheel/issues/170)) ([45539bf](https://github.com/suzworx/flywheel/commit/45539bfc2ae3e9190578bc5fef79d22dfb0e18e1))


### Documentation

* a swallowed error on an external call is a finding ([#177](https://github.com/suzworx/flywheel/issues/177)) ([383a380](https://github.com/suzworx/flywheel/commit/383a380ae8c3a947ad8aec0b0b66784f617c22d6))
* bring the README, the skills and the demo script up to date ([#172](https://github.com/suzworx/flywheel/issues/172)) ([c2c6f6d](https://github.com/suzworx/flywheel/commit/c2c6f6dcb0db0c682b89977959015a5b49f96054))

## [0.8.0](https://github.com/suzworx/flywheel/compare/v0.7.0...v0.8.0) (2026-09-16)


### Features

* a silent finish says why, and every finish names the model ([#149](https://github.com/suzworx/flywheel/issues/149)) ([718d663](https://github.com/suzworx/flywheel/commit/718d663a9015ec3c84bae4835615f10e733eab12))
* add flywheel stats, the factory's own numbers ([#146](https://github.com/suzworx/flywheel/issues/146)) ([f6267fb](https://github.com/suzworx/flywheel/commit/f6267fb31c6ef14193c6cb2fadde18d981f15d8d))
* capture agent sessions and add flywheel trace ([#157](https://github.com/suzworx/flywheel/issues/157)) ([86bd162](https://github.com/suzworx/flywheel/commit/86bd1628b13e10f3b821ebc31d56aefb33281e28))
* confine a worker to its worktree ([#161](https://github.com/suzworx/flywheel/issues/161)) ([7cbeae8](https://github.com/suzworx/flywheel/commit/7cbeae8af8fa654ce0d3060fee177c067352332c))
* flag a run that reaches step 20 with no plan check-in ([#150](https://github.com/suzworx/flywheel/issues/150)) ([89a5c3d](https://github.com/suzworx/flywheel/commit/89a5c3d6a129c16488388f865bfb27bacdc4fb61))
* flywheel init --agents-md, and vendor-neutral lead references ([#151](https://github.com/suzworx/flywheel/issues/151)) ([ddc86bc](https://github.com/suzworx/flywheel/commit/ddc86bc6ded90d0a68c90e1c98e1817445644057))
* init --track/--ignore decides whether flywheel.md is committed ([#148](https://github.com/suzworx/flywheel/issues/148)) ([2f11c45](https://github.com/suzworx/flywheel/commit/2f11c4559b3bea17a261bbf57b0f7cdeaf985a7b))
* record an off-course signal when a run reads outside its worktree ([#154](https://github.com/suzworx/flywheel/issues/154)) ([b94e330](https://github.com/suzworx/flywheel/commit/b94e33035bec4e4739f3325a5b43c75a2227dc98))
* record the peak single-step reasoning, and hint when a run is capped ([#156](https://github.com/suzworx/flywheel/issues/156)) ([b21a79e](https://github.com/suzworx/flywheel/commit/b21a79ea112e871f7e96fc79f80d2e4ca5e507e0))
* stamp the release version into every skill, and warn on stale skills ([#145](https://github.com/suzworx/flywheel/issues/145)) ([5a05139](https://github.com/suzworx/flywheel/commit/5a051394a2d9e9bdef013ba24d47681bb0e51019))
* stop and record a run that goes silent mid-stream ([#158](https://github.com/suzworx/flywheel/issues/158)) ([bacf3cf](https://github.com/suzworx/flywheel/commit/bacf3cfaa8f6acbf58a3683d12ca61179b134bbf))


### Bug Fixes

* a run cut off by the output cap no longer reads as done ([#143](https://github.com/suzworx/flywheel/issues/143)) ([b061afd](https://github.com/suzworx/flywheel/commit/b061afdd91dbab0dd27e655db7bacc0763af2c07))
* goal help shows its arguments, and log --goal refuses an unknown goal ([#140](https://github.com/suzworx/flywheel/issues/140)) ([8891722](https://github.com/suzworx/flywheel/commit/8891722e6e8dcb1673adbef8e1c8d314c0931f44))
* init fills in missing scaffold pieces instead of refusing ([#142](https://github.com/suzworx/flywheel/issues/142)) ([e1601eb](https://github.com/suzworx/flywheel/commit/e1601ebcc3e1ce3ab9fdb5eeab3a98e24b38472a))
* validate tells a persistent host block from a flaky one ([#147](https://github.com/suzworx/flywheel/issues/147)) ([dfceda1](https://github.com/suzworx/flywheel/commit/dfceda14bba88df514d835a40e29fab265532835))
* validate, inspect and verify measure the attempt's own prompt ([#144](https://github.com/suzworx/flywheel/issues/144)) ([ca5a11f](https://github.com/suzworx/flywheel/commit/ca5a11f5f3e6fb2c89ad228612cba68e0df1911c))


### Documentation

* bring the protocol up to date with the kinds and codes that followed it ([#159](https://github.com/suzworx/flywheel/issues/159)) ([b017c08](https://github.com/suzworx/flywheel/commit/b017c08152257e2e2b4465ae6c8653f5677f4ac1))
* write the flywheel protocol and cite it from every skill ([#155](https://github.com/suzworx/flywheel/issues/155)) ([c7203f6](https://github.com/suzworx/flywheel/commit/c7203f6d56faf1c4c5337172f188f025c4ab84c7))

## [0.7.0](https://github.com/suzworx/flywheel/compare/v0.6.0...v0.7.0) (2026-09-16)


### Features

* lint accepts owns patterns, and the docs teach the glob form ([#139](https://github.com/suzworx/flywheel/issues/139)) ([9ba42d5](https://github.com/suzworx/flywheel/commit/9ba42d5d67a73c52521ba22281d872ece6450987))


### Documentation

* document --workdir for validating while other units run ([#137](https://github.com/suzworx/flywheel/issues/137)) ([8900aa4](https://github.com/suzworx/flywheel/commit/8900aa4ae24c45047d9f19521f29c60f730cdf7f))

## [0.6.0](https://github.com/suzworx/flywheel/compare/v0.5.0...v0.6.0) (2026-09-15)


### Features

* a pure Reconcile and a read-only flywheel next ([#118](https://github.com/suzworx/flywheel/issues/118)) ([550c016](https://github.com/suzworx/flywheel/commit/550c016671ce7b5b5035f0ac05db1cf09ffcd477)), closes [#27](https://github.com/suzworx/flywheel/issues/27)
* flywheel cost sums tokens and cost per task and per model ([#122](https://github.com/suzworx/flywheel/issues/122)) ([70c5b6f](https://github.com/suzworx/flywheel/commit/70c5b6f72c1faf5074ddc66c84aab34a311a8245)), closes [#29](https://github.com/suzworx/flywheel/issues/29)
* flywheel handoff summarizes the factory for a new head ([#126](https://github.com/suzworx/flywheel/issues/126)) ([4eca0cc](https://github.com/suzworx/flywheel/commit/4eca0cc2ab10aa508a92aca1ff6a295684ee199d)), closes [#30](https://github.com/suzworx/flywheel/issues/30)
* flywheel lint checks a brief before dispatch ([#124](https://github.com/suzworx/flywheel/issues/124)) ([64a8a3d](https://github.com/suzworx/flywheel/commit/64a8a3d2d69f993c533ea992dac5a087789128fc)), closes [#28](https://github.com/suzworx/flywheel/issues/28)
* init and config validate report what they did; log help lists both verdict sets ([#128](https://github.com/suzworx/flywheel/issues/128)) ([d7b9b29](https://github.com/suzworx/flywheel/commit/d7b9b29d340535f367615914d304134d89ddde79))
* the controller loop records lost and blocked work under a single-controller lock ([#129](https://github.com/suzworx/flywheel/issues/129)) ([0217e2e](https://github.com/suzworx/flywheel/commit/0217e2e6e2dcb2f486af99986d1a7d8a3e622d42))


### Bug Fixes

* run prints the cost rounded to four decimals ([#123](https://github.com/suzworx/flywheel/issues/123)) ([f29487a](https://github.com/suzworx/flywheel/commit/f29487a597ac93db3d8170de36c289ddeed92089)), closes [#81](https://github.com/suzworx/flywheel/issues/81)
* status durations in human units; upgrade notes ([#125](https://github.com/suzworx/flywheel/issues/125)) ([0acb09a](https://github.com/suzworx/flywheel/commit/0acb09a1f967f52418ba94bbf6b8da02c2d29d31))
* the factory's STAGE column shows passed and rejected ([#119](https://github.com/suzworx/flywheel/issues/119)) ([42e204f](https://github.com/suzworx/flywheel/commit/42e204fc9f5de614b30718ccd69b813eb03a2a6a)), closes [#110](https://github.com/suzworx/flywheel/issues/110)

## [0.5.0](https://github.com/suzworx/flywheel/compare/v0.4.0...v0.5.0) (2026-09-15)


### Features

* deterministic runtime phases 1-3: stale results, status, goals, leases ([#112](https://github.com/suzworx/flywheel/issues/112)) ([1f975a2](https://github.com/suzworx/flywheel/commit/1f975a2efd868777abec72dc6568c743c4c1af1a))
* factory ages in human units; flywheel land records a merge ([#114](https://github.com/suzworx/flywheel/issues/114)) ([2941fc5](https://github.com/suzworx/flywheel/commit/2941fc5960666f40391c53ed35e329665a7e5b10)), closes [#110](https://github.com/suzworx/flywheel/issues/110)


### Bug Fixes

* brief hashes survive a checkout that converts line endings ([#115](https://github.com/suzworx/flywheel/issues/115)) ([adccd18](https://github.com/suzworx/flywheel/commit/adccd187671c57615f7cb825e2a22ee27f1e43d3)), closes [#111](https://github.com/suzworx/flywheel/issues/111)

## [0.4.0](https://github.com/suzworx/flywheel/compare/v0.3.0...v0.4.0) (2026-09-15)


### Features

* flywheel help, config set, staff, and stricter gauges ([#107](https://github.com/suzworx/flywheel/issues/107)) ([fbd8d67](https://github.com/suzworx/flywheel/commit/fbd8d67ea3090b5831522559a910b074c097cb04))


### Bug Fixes

* run --delta without --resume sends the delta ([#108](https://github.com/suzworx/flywheel/issues/108)) ([f51cd99](https://github.com/suzworx/flywheel/commit/f51cd996dde4172fff17b965d7635eb59f2d055c)), closes [#106](https://github.com/suzworx/flywheel/issues/106)


### Documentation

* add AGENTS.md, the build manual for agents working on flywheel ([#99](https://github.com/suzworx/flywheel/issues/99)) ([23d712c](https://github.com/suzworx/flywheel/commit/23d712cac0d2bbddde5b269519dc0054787593ae))
* deterministic factory runtime, Phase 0 (report, gaps, design, plan) ([#109](https://github.com/suzworx/flywheel/issues/109)) ([fa2ba45](https://github.com/suzworx/flywheel/commit/fa2ba45600f4ecb1956e742245829e7db3add909))
* flywheel is built by flywheel; the repo moves to suzworx ([#104](https://github.com/suzworx/flywheel/issues/104)) ([6b5df3d](https://github.com/suzworx/flywheel/commit/6b5df3d048748bb63d569ca3fa9778e6641ed45c))
* the factory is files — owned setup, run intelligence ([#103](https://github.com/suzworx/flywheel/issues/103)) ([57c7f3a](https://github.com/suzworx/flywheel/commit/57c7f3abe755c3b33a2ead039cb308b4e0dd9ada))

## [0.3.0](https://github.com/go2sujeet/flywheel/compare/v0.2.0...v0.3.0) (2026-09-13)


### Features

* add flywheel factory, the live view of the factory floor ([#88](https://github.com/go2sujeet/flywheel/issues/88)) ([5d0a5f7](https://github.com/go2sujeet/flywheel/commit/5d0a5f7192e3865ba34612a63fd8c3cba2d577dd))
* add flywheel run, one correct OpenCode dispatch recorded as events ([#78](https://github.com/go2sujeet/flywheel/issues/78)) ([d8e8faa](https://github.com/go2sujeet/flywheel/commit/d8e8faaebef8bcdc1d48f08f601b1ac7087f639c))
* add machine gauges, inspection and verify (validate, inspect, verify) ([#86](https://github.com/go2sujeet/flywheel/issues/86)) ([b86a562](https://github.com/go2sujeet/flywheel/commit/b86a5628d8f07b03473baf92525a2de885071230))


### Documentation

* fold dogfooding learnings into the skills ([#77](https://github.com/go2sujeet/flywheel/issues/77)) ([6c1ce29](https://github.com/go2sujeet/flywheel/commit/6c1ce2902db5399ff96728e73e1dc458998a9b35))
* lead the README with the factory, add real CLI screenshots ([#75](https://github.com/go2sujeet/flywheel/issues/75)) ([77de297](https://github.com/go2sujeet/flywheel/commit/77de2972809cb954971d5765155b3eeac29b8301))
* README screenshots for the gauges and the factory floor ([#90](https://github.com/go2sujeet/flywheel/issues/90)) ([664325d](https://github.com/go2sujeet/flywheel/commit/664325db78dc180b89d135a02fa84188f7c4b216))
* teach the skills the gauges, the factory view and measured worker tactics ([#89](https://github.com/go2sujeet/flywheel/issues/89)) ([b43c293](https://github.com/go2sujeet/flywheel/commit/b43c293655c8851e69faba001a1f132766fcea18))

## [0.2.0](https://github.com/go2sujeet/flywheel/compare/v0.1.2...v0.2.0) (2026-09-13)


### Features

* add an append-only event log with flywheel log and flywheel state ([#70](https://github.com/go2sujeet/flywheel/issues/70)) ([6ca2ba0](https://github.com/go2sujeet/flywheel/commit/6ca2ba082ed9130e520a2525a6e6a25e5d5007ca))
* add the project config package for .flywheel/config.json ([#67](https://github.com/go2sujeet/flywheel/issues/67)) ([f7c1a70](https://github.com/go2sujeet/flywheel/commit/f7c1a70c5bf360ff6fa85105d06808f94bbcc3f4))


### Documentation

* add factory persona skills ([#66](https://github.com/go2sujeet/flywheel/issues/66)) ([d379f14](https://github.com/go2sujeet/flywheel/commit/d379f1460fede4742ca2839ca309b60b8cc39677))
* autonomous shipping protocol and the flywheel factory model ([#64](https://github.com/go2sujeet/flywheel/issues/64)) ([4c84060](https://github.com/go2sujeet/flywheel/commit/4c8406083f536a7e8eeb120d02a51532d850f473))
* design for native feedback, personas, scale and offline ([#34](https://github.com/go2sujeet/flywheel/issues/34)) ([48ac99c](https://github.com/go2sujeet/flywheel/commit/48ac99cd13d0c55a7671a7aac68be270204dc4f7))
* fold consumer feedback into the skills ([#33](https://github.com/go2sujeet/flywheel/issues/33)) ([6db2bb1](https://github.com/go2sujeet/flywheel/commit/6db2bb19bbac20c62d5dcb62338c3c505c59d396))
* forbid workers from rewriting the shared tree and ship the deny policy ([#71](https://github.com/go2sujeet/flywheel/issues/71)) ([561a85f](https://github.com/go2sujeet/flywheel/commit/561a85f882534f77c48722613d71230df29c53ee))

## [0.1.2](https://github.com/go2sujeet/flywheel/compare/v0.1.1...v0.1.2) (2026-09-12)

### Bug Fixes

* release builds stamp the version into `flywheel version` ([#8](https://github.com/go2sujeet/flywheel/pull/8))

### Documentation

* fold field-run findings into the flywheel skills ([#7](https://github.com/go2sujeet/flywheel/pull/7))

## [0.1.1](https://github.com/go2sujeet/flywheel/compare/v0.1.0...v0.1.1) (2026-09-12)

### Bug Fixes

* harden flywheel init and correct skill contracts ([#6](https://github.com/go2sujeet/flywheel/pull/6))

## 0.1.0 (2026-09-10)

### Features

* Go CLI with `flywheel init` and `flywheel version`, plus the flywheel, flywheel-worker and
  flywheel-operator skills ([#5](https://github.com/go2sujeet/flywheel/pull/5))
