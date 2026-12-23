# Agent Workspaces (cw)

A terminal app that keeps your Claude Code and Codex sessions organised in **tabs**, each tab rooted in a
directory, and saves / restores the whole set with one command. Built on tmux; runs on **macOS**,
**Linux** and **Windows (through WSL)**.

```
 ≡ kyc    bug-185 ●2    front    infra ?1   +                                  ? ayuda
          ──────────    ━━━━━    ────────
   fix-matriz ○   review-arb ● yolo   shell     + Claude  + Codex  + Terminal      ~/work/frontend
```

- **Desktop app** (`cw app`, new in 0.8) — the same workspaces in a window of their own: a sidebar
  with the tabs, sessions as browser-like tabs, real terminals (xterm.js) in rounded panels,
  floating right-click panels, dialogs and a settings screen. One session per view by default;
  combine views in columns, rows or a grid. The window is the system's Edge/Chrome engine in app
  mode, served by a small local cw server; sessions keep running in tmux when the window closes
  and reappear when it opens again. On Windows the installer adds a «Agent Workspaces» shortcut
  (Start menu and desktop) that runs it inside WSL.
- **Browser shortcuts for the sessions of a tab** (0.9, both versions): Ctrl+T new Claude session,
  Ctrl+W close it, Ctrl+Shift+T reopen the last closed, Ctrl+Tab / Ctrl+PgDn and Ctrl+Shift+Tab /
  Ctrl+PgUp to switch, Ctrl+Shift+PgUp/PgDn to move, Ctrl+1…8 and Ctrl+9. They can be turned off in
  the settings (Ctrl+W otherwise deletes a word in Claude's prompt).
- **Suspend** a session or a whole tab: Claude stops running (no memory, no CPU) while the session
  keeps its place and its conversation, also across stop/start; Enter or ▶ resumes it.
- **Claude usage per account** (`cw uso`, Alt+u, the app's «Uso»): how much of the 5-hour and the
  weekly windows each account behind the aliases has used, when they reset, and the tokens spent.
- **Historial por alias y modelo**: `cw uso` y el panel «Uso» de la app muestran entrada,
  salida, escritura y lectura de caché. Un proceso local lee los transcripts incrementalmente
  cada hora; `usage_interval_seconds` permite cambiar el intervalo (60–86400 segundos, 0 = 1 hora),
  también desde Ajustes → General. Se conservan 30 días. Las conversaciones históricas en
  carpetas compartidas sin atribución fiable aparecen como «Sin atribuir», sin duplicar tokens.
- **Tamaños de sesiones combinadas**: arrastra los separadores en la app con ratón o pantalla
  táctil; también puedes enfocarlos y usar las flechas. Las proporciones se guardan al reiniciar.
  En CLI, arrastra el borde o usa Ctrl+Alt+flechas.
- **Resources**: memory and CPU of every session with all its processes (Alt+m → Recursos, the
  app's «Recursos»).
- **Resource meter** (app): CPU, RAM, swap and disk of the machine (the WSL VM on Windows) in
  the top right corner, drawn like a game's on-screen display. Clicks go through it; Alt+G or
  Ajustes → Apariencia turns it off.
- **Switch alias when out of quota** (on by default): Claude sessions that show a limit notice
  resume their saved conversation with an alias that has quota.
- **Coordinator sessions**: a session that opens other sessions (or delegates work to them
  with `cw send`) becomes their coordinator. Its subtab and its tab show a purple ◆, and a panel
  at the right of its subtab lists its children with their state; click one to go to it. When a
  child stops on a question or a permission, the coordinator is told and asks you with Claude's
  own question dialog. See «Sesiones que se coordinan entre sí».
- **`cw mcp`**: the same tools as an MCP server (stdio), for any Claude session.
- **Folders**: change a tab's folder (where its new sessions start) and the workspace's default
  folder (where new tabs start).
- **Workspaces** — named sets of tabs. `cw` opens a start screen to create one in the current
  directory or resume a saved one. **Stop** saves the exact state (tabs, directories, sessions,
  their names and which ones were working); **start** reopens everything with `claude --resume`
  and sends a configurable *continue* message to the sessions that were working.
- **Tabs** with a title and a base directory; **sessions** inside them are Claude Code or plain
  shells. Per-tab counters show sessions working (●N) or waiting for a permission (?N).
- **Claude aliases** — named ways of launching claude (env vars + arguments, or your own shell
  alias such as `yolo`, run through your shell). Pick one per session; switching it restarts the
  session in the same conversation, optionally sending the continue message.
  Shell aliases invoking `claude-codex` are supported, and the executable itself
  appears when installed on PATH. Combining views preserves each session's alias
  and process; changing an alias afterwards resumes that session through its launcher.
- Workspaces can be **renamed** (even while open); commands accept the new name or the original id.
- A workspace can also **start from a conversation**: give its ID and it opens in that
  conversation's directory with the conversation resumed.
- An empty tab offers to **resume recent conversations** of its directory, and any conversation
  can be brought in **by its ID** (full or first characters) — for sessions started outside cw.
- **Historial de sesiones** en el menú del workspace (Alt+m en terminal). Guarda las conversaciones
  de Claude y Codex que cw abre en ese workspace. Puedes buscar y retomarlas después de cerrar
  la sesión o apagar el workspace. Si la sesión sigue abierta, el historial te lleva a su panel.
- Menus, dialogs and confirmations are floating popups, and everything is clickable: buttons,
  fields, lists, cards. Right-click a tab or a session for its menu.
- Every tab and session has a ✕ to close it, and ⏻ in the corner stops the whole workspace.
  Right-click any session to rename it; switch the claude alias of a whole tab or workspace at once.
- Colour themes (blue, purple, green, orange, pink, grey) in the configuration menu.
- **Views with several sessions**: right-click a session → *Ver junto a …*, or *Combinar
  sesiones en esta vista* (menu) to pick several and a layout (side by side, stacked, grid).
  Each pane has its own title bar. Views and layouts are saved and restored.
- **Right-click panels** for tabs, views and sessions stay open while you run several actions
  (move, combine, layout, rename, change alias, split out, close).
- **Reorder** tabs and sessions by dragging them in the bar, from the right-click menu, or with
  `Alt+<` / `Alt+>` (tabs) and `Alt+Shift+←/→` (sessions).

El producto se llama **Agent Workspaces**; conserva el comando `cw`, los workspaces guardados y los accesos de instalación anteriores. Los releases mantienen paquetes con los nombres antiguos para que los actualizadores existentes sigan funcionando.

## Packages

Each release ships two packages with the same engine and the same saved format:

| Package | Contents |
|---|---|
| `agent-workspaces-<v>-{windows,macos,linux}` | desktop app (`cw app`) **and** the terminal version, with shortcuts (Start menu, `~/Applications`, Linux menu) |
| `cw-terminal-<v>-{windows,macos,linux}` | terminal version only (built with `-tags terminal`: no web UI, no server) |

`cw update` keeps each install on its own package. (`cw-<v>-{linux,macos}` are kept for the updater of 0.9 and older.)

## Install

Download your package from the
[latest release](https://github.com/Lorenzo2345612/claude-workspaces/releases/latest):
`agent-workspaces-<v>-<os>` for the desktop app (it includes the terminal version too), or
`cw-terminal-<v>-<os>` for the terminal version only. A step-by-step guide in Spanish is in
[`packaging/INSTALAR.md`](packaging/INSTALAR.md).

The installer asks before each step: it installs **tmux ≥ 3.3** (Homebrew / apt / dnf / pacman /
zypper / apk, or builds it from source when the distro ships an older one), copies `cw` to
`~/.local/bin`, creates the app shortcut (desktop package only) and offers to install
**Claude Code** with its official installer.

### macOS

```sh
cd ~/Downloads
tar xzf agent-workspaces-<v>-macos.tar.gz      # or cw-terminal-<v>-macos.tar.gz
cd agent-workspaces-<v>-macos
sh install.sh
```

- Homebrew is offered when missing (it asks for your Mac password).
- The desktop package adds **Agent Workspaces.app** to `~/Applications` (Finder → your home
  folder → Applications; drag it to the Dock). `cw app` in a terminal opens it too.
- The app window is Chrome, Edge, Chromium or Brave in app mode; without any of them it opens as
  a tab of your default browser.
- Open a new terminal afterwards so `~/.local/bin` is on the `PATH`.
- Terminal version: its `Alt` shortcuts use the **Option** key — enable *“Use Option as Meta
  key”* in Terminal (*Settings → Profiles → Keyboard*) or iTerm2 (*Profiles → Keys → Left Option
  key: Esc+*).

### Windows (through WSL)

1. Unzip `agent-workspaces-<v>-windows.zip` (or `cw-terminal-<v>-windows.zip`).
2. Double-click **`install.cmd`**. Without WSL it offers to install Ubuntu (admin permission and
   a restart); run `install.cmd` again afterwards.
3. Open **Agent Workspaces** from the Start menu or the desktop (desktop package). The terminal
   version is the **cw** profile of Windows Terminal, or `cw` in any Ubuntu terminal.

### Linux

```sh
tar xzf agent-workspaces-<v>-linux.tar.gz      # or cw-terminal-<v>-linux.tar.gz
cd agent-workspaces-<v>-linux
sh install.sh
```

The desktop package adds **Agent Workspaces** to the applications menu; `cw app` opens it from a
terminal.

### Updates

Both versions tell you when a new release is out and install it from there (the start screen of
`cw`, a popup when entering a workspace, or a card in the app). `cw update` does it from the
command line. Each install updates from its own package.

## Use

```sh
cw                 # start screen: new workspace here, or resume one
cw new             # new workspace in the current directory
cw new --id ID     # new workspace around an existing Claude or Codex conversation (full ID or prefix)
cw ls              # list workspaces
cw stop NAME       # save and shut down
cw update          # self-update to the latest release (--check only reports)
cw help
```

| Key | Action |
|---|---|
| `Alt+m` | menu |
| `Alt+t` | new tab |
| `Alt+n` | new session (Claude or terminal) |
| `Alt+e` | all sessions: edit name / claude alias / arguments, close |
| `Alt+p` | switch the claude alias of the current session |
| `Alt+←/→`, `Alt+↑/↓`, `Alt+1..9` | move between sessions and tabs |
| `Alt+h` | help |

## Abrir Markdown desde Claude

Dentro de una sesión de cw, en la app o en la terminal, ejecuta:

```sh
cw open -- docs/plan.md
```

No requiere MCP. Al iniciar cada sesión de Claude, cw añade una instrucción
al system prompt para que Claude descubra el comando y lo ejecute con Bash cuando le
pidas mostrar un documento, en lugar de abrir editores externos como VS Code, sin
modificar el `CLAUDE.md` del proyecto. Las sesiones ya abiertas deben reiniciarse para
recibir esa instrucción. Las rutas relativas parten del directorio actual.

Desde otra terminal, indica el destino antes de la ruta:

```sh
cw open --workspace NOMBRE --session ID -- docs/plan.md
cw open --workspace NOMBRE --tab 1 --view 1 -- docs/plan.md
```

En la app, cada archivo se abre en una subpestaña de la vista, junto a «Sesiones»; abrir
el mismo archivo selecciona su subpestaña existente. Puedes alternar, cerrar documentos
y actualizar su contenido sin detener las sesiones. Las subpestañas se guardan con
el workspace.

En la terminal, cada archivo se abre como otra subpestaña de la pestaña, junto a sus
sesiones, con el visor que trae el propio cw: no hay que instalar nada aparte y llega
con cada actualización. Desplázate con ↑↓, PgUp/PgDn, Inicio/Fin o la rueda del ratón;
`q`, Esc o el ✕ de la barra lo cierran. Estos documentos no se guardan con el workspace.

Admite `.md` y `.markdown`, UTF-8, hasta 2 MiB, en modo de solo lectura. El visor muestra
encabezados, listas, negritas, citas, enlaces y bloques de código; no ejecuta HTML, no
carga recursos remotos y descarta los caracteres de control del archivo.

## Sesiones que se coordinan entre sí

Cada sesión de Claude que abre cw puede manejar el workspace y hablar con las demás
sesiones mediante comandos que ejecuta con Bash. No necesita MCP ni la mensajería
propia de Claude. cw se los explica en el system prompt; las sesiones que ya estaban
abiertas deben reiniciarse para recibirlo.

```sh
cw yo                                         # workspace, pestaña, vista e id de esta sesión
cw tool                                       # lista las herramientas y sus opciones
cw tool listar_pestanas                       # pestañas del workspace actual
cw tool listar_vistas --pestana 2             # subpestañas (vistas) y sus sesiones
cw tool leer_sesion --sesion beta --lineas 80
cw tool pestana --accion nueva --titulo API --carpeta ~/api --iniciar codex --nombre backend
cw tool sesion --accion nueva --tipo codex --nombre tests   # subpestaña hermana en tu pestaña
cw send backend -- "Revisa el endpoint /login y dime qué falla"
```

`cw tool` ofrece las mismas herramientas que `cw mcp`, con `--clave valor`; si no indicas
el workspace, usa el de la sesión. `sesion --accion nueva` sin `--pestana` abre la sesión en la pestaña de
quien la pide, como subpestaña hermana; las instrucciones piden a quien coordina abrir así sus
sesiones de apoyo y crear pestañas nuevas solo si el usuario lo pide.

`cw send <sesión> -- <mensaje>` escribe el mensaje en la otra sesión (por id o nombre), tal
cual, sin cabecera. Cuando esa sesión termina su turno, el hook `Stop`
toma su respuesta final y la escribe en la sesión que envió el mensaje, como un mensaje nuevo
con la cabecera «Respuesta de la sesión…». Quien envía no tiene que esperarla ni sondearla.
Si el turno termina con procesos en segundo plano, llega una respuesta por mensaje, marcada como
parcial; los avances siguientes no se entregan, y la final llega cuando no queda ninguno. Mientras
tanto, `listar_sesiones` muestra la sesión como `en segundo plano`.
La respuesta queda guardada en `run/replies` hasta que se escribe en la sesión que la espera: si la
entrega se interrumpe, cw la reintenta durante un día. Un mensaje que llega justo cuando el turno
termina espera la respuesta del turno siguiente.
Si estaba trabajando, el mensaje queda en cola. Si estaba esperando una pregunta o suspendida,
cw reintenta durante una hora. La respuesta no arma otra ruta de vuelta, así que no rebota.
Si alguien estaba escribiendo en la caja de la sesión de destino, ese texto no se pierde. En
Claude, cw lo aparta con Ctrl+S (stash), envía el mensaje y Claude lo devuelve solo y exacto,
también si el mensaje queda en cola porque estaba trabajando. En Codex, que no tiene stash,
cw lee el borrador de la pantalla, vacía la caja, envía y vuelve a pegarlo; un salto de línea
que coincida justo con el ancho de la caja puede volver como espacio. Si no puede apartar el
borrador, no envía nada y lo dice. Esto vale también para las respuestas que vuelven.
`--sin-respuesta` envía sin pedir respuesta; `-` como mensaje lo lee de stdin. A sesiones de
terminal se les escribe el comando, pero no devuelven respuesta.

### Coordinadoras e hijas

Una sesión que abre otra con `cw tool sesion|pestana --accion nueva`, o que le delega trabajo
con `cw send`, pasa a ser su **coordinadora**, y la otra, su **hija**. cw lo guarda con el
workspace.

- La subpestaña de la coordinadora y su pestaña muestran un ◆ morado.
- A la derecha de su subpestaña aparece un panel con sus hijas y su estado (trabajando,
  pregunta, lista, suspendida). Un clic lleva a la subpestaña de la hija; en la terminal
  también sirven ↑↓ y Enter. El panel desaparece cuando ya no quedan hijas.
- Si una hija se detiene con una pregunta o un permiso, no puede terminar su turno. cw le
  manda a la coordinadora la pregunta, sus opciones y el comando para responder, y le pide
  hacértela con el diálogo de preguntas de Claude (AskUserQuestion) en vez de escribírtela.
  Con tu respuesta, la coordinadora contesta con `cw tool responder_pregunta`; los permisos
  solo se responden con `--confirmado_por_usuario`.
- Si una sesión nueva se abre en una carpeta que Claude no conocía, Claude pregunta si confías
  en ella. `cw send` lo detecta al instante (antes esperaba 45 s) y explica cómo aceptarlo
  después de preguntarte: `cw tool responder_pregunta --sesion X --opcion 1
  --confirmado_por_usuario`.

### Saber si corre en cw, y dónde

Cada panel que abre cw tiene tres variables de entorno, que solo existen dentro de cw:
`CW_WS` (workspace), `CW_SLOT` (id de la sesión) y `CW_BIN` (ruta del ejecutable de cw,
aunque no esté en el PATH). Con ellas, un agente comprueba de forma determinista si corre
en cw. `"$CW_BIN" yo` devuelve en JSON dónde está ahora: workspace y su título, si es la
app o la terminal, pestaña, subpestaña (vista), id, nombre y estado. Fuera de cw falla con
código 1.

### Plugin con skills para Claude y Codex

```sh
cw plugin              # instala o actualiza (también: cw plugin instalar)
cw plugin --codex      # solo Codex; --claude solo Claude
cw plugin desinstalar
cw plugin ruta         # escribe el marketplace y muestra su carpeta
```

El plugin `cw` trae dos skills. La skill `cw` cubre la detección, `cw yo`, pestañas,
subpestañas, sesiones y documentos. La skill `cw-coordinar` cubre `cw send` y las
respuestas. Va dentro del binario: `cw plugin` lo escribe en `~/.local/share/cw/plugin` como
marketplace local para los dos agentes y lo instala con `claude plugin` y `codex plugin` en
cada cuenta que usan los alias (cada `CLAUDE_CONFIG_DIR` o `CODEX_HOME` distinto). Vuelve a
ejecutarlo después de actualizar cw para llevar las skills a la nueva versión. Las sesiones
abiertas deben reiniciarse para cargarlo.

## Claude y Codex: retomar entre agentes

Todos los accesos para crear sesiones ofrecen **Claude** y **Codex** por separado: botones de la barra lateral, pantalla de pestaña vacía, menús, diálogos de sesión y creación de pestañas. Elige el agente y después uno de sus aliases.
Codex se ejecuta con su CLI nativa; sus argumentos se configuran por separado con
`codex_args` y su ejecutable con `codex_command` (por defecto `codex`). No necesita
que Claude esté instalado. Al importar un alias del shell que ejecuta `codex`, cw lleva
sus argumentos y variables de entorno al ejecutable de Codex.

En el menú contextual de una sesión, **Retomar con Codex** y **Retomar con Claude**
piden elegir el alias de destino y reemplazan el agente en la misma subpestaña, conservando
su nombre, carpeta y posición. El proceso anterior se cierra; su conversación permanece en disco.
En **Configuración → General**
de la app, o en **Alt+m → Configuración** de la terminal, escribe el nombre de la skill
que existe en tu proyecto para cada destino:

- `resume_codex_skill`: por defecto `retomar-con-codex`.
- `resume_claude_skill`: por defecto `retomar-con-claude`.

El primer mensaje será, por ejemplo:

```text
$retomar-con-codex retoma la sesión de claude con id 01234567-89ab-cdef-0123-456789abcdef
```

El prefijo se añade según el agente de destino: `/nombre-skill` para Claude y `$nombre-skill` para Codex. Puedes configurar solo el nombre o incluir el prefijo; cw lo normaliza sin duplicarlo.

La skill del proyecto debe saber recuperar el contexto del agente de origen usando ese ID;
cw envía la instrucción y no convierte los historiales. No se copian los argumentos del
agente de origen. Al restaurar el workspace, cada conversación se reabre con su propio
agente (`codex resume ID` o `claude --resume ID`). Mientras el traspaso está pendiente, cw
guarda la conversación de origen y puede reintentar el traspaso si el destino aún no tiene
conversación. Si el agente sale, su panel sigue en el workspace y permite reabrir la sesión.

Codex debe admitir hooks de ciclo de vida. Si muestra **Hooks need review**, elige
**Review hooks** para revisar los hooks de cw y autorizar el registro del ID real y la
actividad de la sesión. También puedes revisarlos con `/hooks`. Codex conserva la decisión
para las siguientes sesiones que usen la misma cuenta y definición de hooks.
Si se omitió `SessionStart`, el siguiente evento de actividad también registra el ID.
Sin hooks habilitados y autorizados, cw no puede identificar ni restaurar una conversación
nueva de Codex. Véase la [documentación oficial de hooks](https://learn.chatgpt.com/docs/hooks).
El panel de consumo y el cambio automático por cuota siguen usando las cuentas de Claude.

## Sonidos de notificación

La app y la versión de terminal ofrecen los **16 sonidos** del selector de prueba.
Por defecto, una pregunta o un permiso pendiente usa **10 · Doble toque corto**;
al terminar un turno de trabajo se usa **11 · Doble toque ascendente**.

Configúralos en **Ajustes → Sonidos** de la app o **Alt+m → Configuración** de la
terminal. Cada evento tiene su propio selector, la opción **Sin sonido** y un botón
para escuchar la muestra. El volumen es compartido; **0** silencia los dos avisos.
Los campos de configuración son `question_sound`, `completion_sound` y `sound_volume`
(IDs `01`–`16` o `none`; volumen `0`–`100`, inicialmente `40`).

El aviso de pregunta suena una vez al entrar en espera de respuesta. El de finalización
suena cuando una sesión de Claude/Codex que estaba trabajando termina su turno;
no se dispara por abrir, restaurar, suspender una sesión ni por un fallo de ejecución.
Los hooks repetidos no duplican el mismo aviso. 
Si Codex deja terminales en segundo plano, la sesión sigue como **trabajando** y el
aviso de finalización se emite cuando termina la última.

La reproducción ocurre en el equipo que ejecuta cw, también si la app está en segundo
plano. En Windows/WSL se usa el audio nativo de Windows; en macOS, `afplay`; en Linux,
un reproductor disponible entre `paplay`, `pw-play`, `aplay`, `ffplay` o `play`.
Si falla la reproducción, el diagnóstico queda en `run/sound-error.log` dentro de los
datos de cw. No se requiere conexión a Internet para generar los sonidos.

En Codex, autoriza los hooks de cw con `/hooks`. Reinicia las sesiones antiguas para
recibir el hook que detecta solicitudes de respuesta mediante herramientas. Estos
avisos corresponden a las sesiones de agentes, no a comandos arbitrarios del shell.

## Avisos pendientes y contador

Las preguntas y los trabajos terminados también quedan en una **bandeja de avisos
sin leer**, independiente de los sonidos. En la app, abre **🔔 Avisos** en la barra
superior (también está en la pantalla de inicio); en terminal, pulsa **Alt+B** o
haz clic en el contador de la barra. La bandeja incluye todos tus workspaces.

Cada aviso identifica el workspace y la sesión. Puedes ir a la sesión, marcar un
aviso como leído o marcar todos. Al navegar a una sesión se consumen sus avisos;
una pregunta deja de estar pendiente cuando se responde. Un trabajo terminado
permanece sin leer hasta que se revisa o comienza un nuevo turno. Se conservan
el nombre, la posición y la vista al abrir una sesión desde la bandeja.

El contador aparece junto a las sesiones, en la barra de terminal y en el título
y favicon de la app. Los avisos se guardan en `notifications.json` dentro de los
datos de cw, por lo que sobreviven al cierre de la ventana y a reinicios.
Cerrar una sesión elimina sus avisos; apagar un workspace los conserva.

En Windows/WSL se actualiza el distintivo del icono de las ventanas de Agent
Workspaces en la barra de tareas y se solicita atención al recibir avisos nuevos.
Las aplicaciones web instaladas también usan la API de badges cuando está
soportada. La visualización del distintivo depende del navegador, del sistema
y de las opciones de insignias de la barra de tareas; el contador interno y la
bandeja siempre permanecen disponibles. El diagnóstico de la integración nativa
se escribe en `run/notification-badge-error.log` si hay un error.

En la app, un aviso de un workspace abierto en terminal lleva a la pantalla de
ese workspace; allí puedes decidir abrirlo en la app o revisarlo desde terminal.
Los avisos de workspaces apagados no se marcan como leídos por intentar abrirlos.
Vuelve a entrar en los workspaces de terminal que ya estaban abiertos para cargar
el contador y los atajos nuevos.

## How it tracks Claude sessions

Each new session gets a UUID from cw and starts with `claude --session-id <uuid> --name <name>`.
Hooks passed through `--settings` (they add to your own hooks) record the current session ID —
it changes under `/clear` or `/resume` — and whether the session is working, waiting for a
permission or idle. State lives in `~/.local/share/cw/workspaces/<name>.json` and is autosaved
while a workspace runs; settings in `~/.config/cw/config.json`.

## Build

Requires Go 1.26 (or Docker). `sh packaging/build.sh 0.1.1` cross-compiles every platform in a
`golang` container and writes the packages to `dist/`. `./install.sh` builds and links a local copy.

### Elegir una conversación para retomar

En terminal y en la app, **Retomar conversación** abre un listado de las
100 conversaciones de Claude y Codex más recientes de las cuentas configuradas, ordenadas
por última actividad. Busca por nombre, primer mensaje, carpeta o ID; puedes
seguir pegando un ID completo o parcial. En terminal, usa las flechas para recorrer
la lista y Enter para continuar; en la app, selecciona una fila y pulsa Retomar.
Se conserva la carpeta original y se indica si la conversación ya está abierta.
Una conversación de Codex (de `$CODEX_HOME/sessions`, sin ejecuciones `codex exec` ni
subagentes) se retoma con `codex resume`; si eliges un alias del otro agente, cw la pasa
con la skill de retomar configurada.

Cuando Codex se actualiza a sí mismo termina con «Please restart Codex»; cw detecta esa
salida y vuelve a abrir la sesión en su conversación.
