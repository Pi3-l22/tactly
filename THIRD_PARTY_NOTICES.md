# Third-party notices

## Featured style sources

The rules of the featured styles in `internal/prompt/templates/styles/featured-*.md`
were researched from the following open-source projects and rewritten for
Tactly's single-message output, privacy and boundary requirements. Nothing is
downloaded or executed from these projects at runtime. Character styles are
entertainment personas and do not represent the views of any real person.

| Project | Author | Used for | License |
|---|---|---|---|
| [qingsheng-skill](https://github.com/tomwong001/qingsheng-skill) (commit `ea23b10`) | tomwong001 | 情圣 / Charmer | see repository LICENSE |
| [goutoujunshi](https://github.com/shengjidaguai-china/goutoujunshi) (commit `4ced1d5`) | shengjidaguai-china | 狗头军师 / Strategist | see repository LICENSE |
| [tiangou-skill](https://github.com/Fhui/tiangou-skill) (commit `358697b`) | Fhui | 舔狗 / Devoted | MIT (declared in README) |
| [crush-skills](https://github.com/xiaoheizi8/crush-skills) (commit `232be3b`) | xiaoheizi8 | 暗恋对象 / Secret Crush | see repository LICENSE |
| [moon-lovers-skill](https://github.com/phoenixlucky/moon-lovers-skill) (commit `7a9b991`) | phoenixlucky | 白月光 / Moonlight series | MIT (declared in package.json) |

## Software dependencies

Tactly is built on, among others:

| Component | License |
|---|---|
| [Wails v3](https://github.com/wailsapp/wails) | MIT |
| [modernc.org/sqlite](https://gitlab.com/cznic/sqlite) | BSD-3-Clause |
| [zalando/go-keyring](https://github.com/zalando/go-keyring) | MIT |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto), [x/text](https://pkg.go.dev/golang.org/x/text) | BSD-3-Clause |
| [React](https://react.dev), [React Router](https://reactrouter.com) | MIT |
| [Radix UI](https://www.radix-ui.com) | MIT |
| [Tailwind CSS](https://tailwindcss.com) | MIT |
| [lucide-react](https://lucide.dev) | ISC |
| [sonner](https://sonner.emilkowal.ski), [zustand](https://github.com/pmndrs/zustand) | MIT |

Full license texts ship with each dependency (`go mod vendor` / `node_modules`).
