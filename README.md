# hanariu

Templ Atomic Design System.

* **WARNING**: this is repository is under development!
* **INFO**: branch is a potential new version of Hanariu without Tailwind.


## Styling (no Tailwind)

Protons, atoms and molecules live in `pkg/hanariu/protons/<component>/`, `pkg/hanariu/atoms/<component>/` and `pkg/hanariu/molecules/<component>/`, each with its `.templ` file and a `style.css`.

* Every element gets a single class: `hn-<component>` (inner parts: `hn-<component>__<part>`).
* Component props are exposed as data attributes, e.g. `<div class="hn-badge" data-size="md" data-color="primary">`.
* Dark mode is enabled by a `dark` class on an ancestor (e.g. `<html class="dark">`).
* Colors come from CSS variables `--color-{primary,secondary,warning,danger,success,info}-{50…900}`
  (same names as a Tailwind v4 `@theme`), which the application must define.

Stylesheets are embedded in the `protons`, `atoms` and `molecules` packages:

```go
import (
	"github.com/hanariu/hanariu/pkg/hanariu/atoms"
	"github.com/hanariu/hanariu/pkg/hanariu/molecules"
	"github.com/hanariu/hanariu/pkg/hanariu/protons"
)

protons.CSS() + atoms.CSS() + molecules.CSS()   // all style.css files concatenated
protons.Styles, atoms.Styles, molecules.Styles  // embed.FS, e.g. http.FileServerFS(atoms.Styles)
```
