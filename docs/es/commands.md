# Referencia de comandos

[English](../en/commands.md) · [Português (Brasil)](../pt-BR/commands.md) · **Español**

[Primeros pasos](getting-started.md) · [Solución de problemas](troubleshooting.md)

La CLI admite inglés y portugués de Brasil para los mensajes dirigidos a personas. Ejecuta
`cerne <comando> --help` para consultar el contrato completo implementado por tu versión instalada.

<!-- AUTO-GENERATED: mantener sincronizado con cmd/cerne/ y los contratos de la CLI. -->

## Instalador standalone

Las releases para Linux y macOS publican `install.sh`, `checksums.txt` y binarios para `amd64` y
`arm64`. El instalador acepta `--version <version>`, `--runtime <codex|claude|antigravity>` y `--help`.
Instala solo `~/.local/bin/cerne`, verifica SHA-256 y que el binario instalado reporte exactamente la
versión solicitada antes de promoverlo, rechaza destinos que sean directorios o symlinks, nunca usa
`sudo` y nunca edita archivos de perfil del shell.

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
```

## Opciones globales

- `cerne --help` muestra los comandos disponibles y las opciones globales.
- `cerne --version` muestra la versión instalada como identificador SemVer estable.
- `cerne --lang <en|pt-BR> ...` selecciona el idioma para una sola ejecución sin guardarlo.

`CERNE_LANG` ofrece la misma sustitución temporal. La precedencia es `--lang`, `CERNE_LANG`, la
preferencia guardada y, por último, `en`. La selección solo modifica mensajes para personas;
comandos, flags, campos JSON, identificadores, códigos de salida y `--version` permanecen estables.

## `cerne config <set language <en|pt-BR>|get language|unset language>`

Administra la preferencia de idioma del usuario actual en `~/.cerne/config.json`. `set` guarda un
idioma compatible, `get` muestra el valor guardado y `unset` elimina la preferencia para volver al
valor predeterminado de compatibilidad. Para reparar una configuración normal inválida, usa una
selección temporal, por ejemplo:

```sh
cerne --lang en config set language en
```

Cerne rechaza enlaces simbólicos y rutas de configuración inseguras en lugar de seguirlos.

## `cerne`

Sin argumentos, en una terminal, muestra la versión y, dentro de un workspace, qué está listo, desactualizado o
ausente, con un único próximo paso. Solo lee archivos locales y devuelve estado `0`. Redirigido, es uso
inválido: el mensaje va a stderr con estado `2`.

## `cerne setup [--plain]`

Completa el workspace más cercano o crea uno si no existe. Hace como máximo cinco preguntas (dónde está el
código, dónde crear el workspace, qué chat usas, quién escribe el código y qué workflow de especificación) y
omite las que el workspace ya responde o que tienen una sola opción. Cada sugerencia se acepta con Enter.

En un workspace existente también propone convertir un manifiesto antiguo, actualizar las skills de Cerne
desactualizadas en todos los chats conectados, reinstalar un triaje modificado y preparar un workflow declarado.
Con un manifiesto antiguo hay una pregunta más: después de convertirlo, todos en el workspace necesitan Cerne
0.16.0 o posterior.

Antes de cambiar algo, lista cada efecto con el comando equivalente, los archivos que cambian en tu carpeta
personal y el acceso a la red, y pide una confirmación. Ejecuta los mismos comandos descritos en esta
referencia, con sus comprobaciones y registros de auditoría. La elección de quién escribe el código vale para
este workspace.

| Situación | Resultado |
| --- | --- |
| Rechazo, Esc, Ctrl-C o fin de la entrada antes de confirmar | Nada cambia, estado `0` |
| Un paso falla o se interrumpe | Los completados se conservan, los que dependen de él no se ejecutan, estado `1`; ejecútalo de nuevo para continuar |
| No falta nada | Nada cambia, estado `0` |
| stdin o stdout no es una terminal | Rechazo con los comandos equivalentes, estado `1` |

Elige con las flechas, `j`/`k` o números. `--plain`, o `TERM=dumb`, usa listas numeradas, que también sirven a
lectores de pantalla. El triaje necesita `cerne` en `PATH`. El asistente nunca instala agentes ni herramientas
de workflow, inicia un agente, hace commit o push, ni cambia tu código.

## `cerne init <project-name> [--source ... | --clone ...] [--workflow ... [--runtime ...]]`

Crea un workspace debajo del directorio actual. El destino debe estar ausente o ser un directorio
normal vacío; los enlaces simbólicos y destinos no vacíos se rechazan. El contenido existente nunca
se reemplaza. Si ocurre un fallo, Cerne revierte solo los artefactos creados por ese intento.
Cada knowledge nuevo incluye un `README.md` neutral respecto al workflow en el idioma efectivo `en`
o `pt-BR`, con la finalidad de las colecciones, los límites entre los repositorios y comandos seguros.

El nombre utiliza entre 1 y 255 caracteres ASCII, comienza con una letra o número y puede continuar
con letras, números, `.`, `_` o `-`. Se rechazan los nombres reservados de Windows y los terminados
en `.`.
Sin `--workflow`, el comportamiento no cambia. Con él, Cerne ejecuta el provider instalado solo en
knowledge y sin interacción. `--runtime codex|claude` se acepta solo con `--workflow speckit`;
prepara descubrimiento local para esa invocación sin persistir el agente. Un ejecutable ausente
genera una advertencia; un provider ejecutado que falla conserva el workspace base y devuelve error
operativo.

`--source` valida y vincula un working tree local existente sin modificarlo. `--clone` rechaza
HTTP, `git://`, `ext::`, helpers desconocidos, valores similares a opciones, credenciales
embebidas, query y fragmento antes de ejecutar Git. La autenticación, los redirects y los filtros
de checkout siguen bajo responsabilidad de Git; Cerne desactiva los prompts controlables, pero los
helpers externos aún pueden fallar o actuar fuera del control portable de la CLI. El clon no añade
depth, branch, submódulos, LFS, push ni fetch extra. Cualquier opción de source puede combinarse
con `--workflow`; source y clone siguen siendo exclusivos.

Cada clon iniciado crea primero una auditoría saneada en `knowledge/runs/source-clone.json`. Los
fallos previos al clon revierten el intento. Los posteriores conservan knowledge y la auditoría,
eliminan solo el staging privado de Cerne e informan que el workspace quedó incompleto. La promoción
nunca reemplaza un source concurrente; si falla la auditoría final tras la promoción, el source
válido permanece.

## `cerne restore <origen-knowledge> [--source <ruta> | --clone <origen-source>] [--use-declared-origins]`

Clona knowledge, lee el nombre del workspace desde `cerne.json` y luego clona source en la ruta
portable del manifiesto o vincula una raíz Git local no bare sin modificarla. El destino debe estar
ausente. Se rechazan sin reemplazo layouts existentes, concurrentes, solapados, con symlink,
parciales, provider desconocido o Git no independiente. Un workflow listo o pendiente se conserva,
pero nunca se ejecuta.

Cada intento válido inicia antes de Git un registro privado y saneado en `~/.cerne/audit`. Se
excluyen orígenes, credenciales, salida Git, argumentos, entorno y rutas absolutas de repositorios.
La autenticación y los redirects siguen siendo comportamiento del Git externo. Los fallos revierten
solo artefactos cuya identidad aún pertenece al intento; repetir el comando es la recuperación
soportada, sin `--resume`. Éxito/ayuda usan stdout y estado `0`, fallos operativos, incluido
un origen inválido en el manifiesto, stderr/`1`, y uso inválido u origen inválido en los argumentos
stderr/`2`. Restore autoriza solo los clones indicados o
confirmados y no autoriza workflow, agente, push, merge, fetch extra,
submódulos, instalación, publicación ni deploy.

```sh
cerne restore git@host:org/knowledge.git
cerne restore git@host:org/knowledge.git --use-declared-origins
cerne restore ../knowledge.git --clone ../source.git
cerne restore git@host:org/knowledge.git --source ../source-existente
```

Sin `--source` ni `--clone`, restore usa los orígenes declarados en el manifiesto con
[`cerne origin set`](#cerne-origin-setunset-nombre). Antes del primer clon de código muestra en stderr el
nombre, el origen y el destino de cada repositorio y pide confirmación. Solo `y`, `yes`, `s` o `sim`
autoriza; cualquier otra respuesta, el fin de la entrada o una interrupción en la pregunta cancela y revierte.

| Opciones | `source` | Adicionales con origen |
| --- | --- | --- |
| Ninguna, en una terminal | Origen declarado, tras confirmación | Clonados tras la misma confirmación |
| Ninguna, sin terminal | Uso inválido, estado `2` | No se accede a ellos |
| `--use-declared-origins` | Origen declarado, sin pregunta | Clonados |
| `--source` o `--clone` | La opción indicada | No clonados |
| `--source` o `--clone`, con `--use-declared-origins` | La opción indicada | Clonados |

Los orígenes declarados deben ser `https` o `ssh`, sin credenciales, query ni fragmento. Si falla un
clon, se revierte toda la restauración. Los adicionales no obtenidos se listan al final con el comando
`cerne link` que los registra de nuevo. Se rechaza un knowledge cuyo manifiesto aún usa el formato
anterior; consulta la [solución de problemas](troubleshooting.md#el-manifiesto-usa-el-formato-anterior).

## `cerne skill install <codex|claude|antigravity> [cerne-context|cerne-product-discovery|cerne-git-workflow|repo-polish|ponytail] [--global]`

Sin argumento de skill, instala todo el portafolio compatible. Codex y Claude reciben `cerne-context`,
`cerne-product-discovery` y `cerne-git-workflow`; Antigravity recibe `cerne-git-workflow`. Todos los agentes
reciben también las skills de terceros `repo-polish` y `ponytail`. Con argumento de skill, instala exactamente
esa skill.

| Agente | En el workspace (por defecto) | En la máquina (`--global`) |
| --- | --- | --- |
| Claude Code | `.claude/skills` | `~/.claude/skills` |
| Codex | `.agents/skills` | `~/.codex/skills` |
| Antigravity | `.agents/skills` | `~/.gemini/config/skills` |

Por defecto, las skills van a la raíz del workspace más cercano y afectan solo a ese proyecto. Abre el agente en
esa raíz: no las busca desde dentro de un repositorio. Codex y Antigravity comparten la misma carpeta. Fuera de
un workspace, el comando se rechaza, salvo que uses `--global`, que instala para todos tus proyectos.

Claude Code siempre prefiere la copia de la máquina, y Codex muestra las dos. Por eso, antes de instalar en un
workspace, Cerne mira la copia de la máquina de cada skill:

| Copia de la máquina | Qué pasa en el workspace |
| --- | --- |
| Ausente | La skill se instala o se actualiza |
| Misma versión o más nueva | Se usa la de la máquina y no se instala nada |
| Más antigua | Esa skill no se instala; actualízala con `--global`, o a mano si Cerne no la instaló |
| No reconocida | Esa skill no se instala; mueve la copia antes |

Una skill oficial que no se puede instalar no impide las demás, y el comando devuelve estado `1`.

Los [pasos delegados](#cerne-delegate-readwrite---pipeline-flujo---stage-paso---task-texto----task-file-archivo-opciones)
reciben la lista de las skills de Cerne instaladas que su agente aún no carga, en cualquier rol y flujo. Solo se
ofrecen copias de esta versión sin cambios, y los límites del paso prevalecen sobre las skills.

`cerne-product-discovery` evalúa críticamente ideas de producto y features sin crear archivos ni
iniciar un workflow por defecto. Cuando una idea está lista y Spec Kit está configurado, solicita una
autorización nueva antes de entregar el resumen mínimo del descubrimiento a `speckit-specify`. La skill
no está disponible para Antigravity en esta versión porque el puente Spec Kit de Cerne soporta Codex y
Claude.

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (versión 0.1.2, MIT) evalúa la presentación
de un repositorio GitHub; para usarla se necesita Python 3.11+, Git e internet.
[`ponytail`](https://github.com/DietrichGebert/ponytail) (versión 5.4.0, MIT) cambia cómo el agente escribe código: solo en este proyecto por defecto, en todos con `--global`. Solo se instalan la skill principal
y la licencia, no los hooks, comandos ni otras skills de ese proyecto. Di `"stop ponytail"` para
desactivarla en una conversación; borra su carpeta de skill para quitarla, e instala el portafolio de nuevo
para traerla de vuelta.

Ninguna de las dos skills de terceros viene en el binario: Cerne las descarga con Git, sin usar
credenciales, y solo las instala si el contenido coincide con la revisión y la integridad fijadas en esta
versión de Cerne. Ningún archivo de esas skills se ejecuta durante la instalación. Cerne nunca busca
versiones más nuevas; una nueva versión fijada llega con una nueva release.

Si ya tienes `repo-polish` o `ponytail`, Cerne compara el `metadata.version` de tu copia en la máquina con la versión fijada. Busca en el perfil del agente, siguiendo enlaces simbólicos, y para Codex y Antigravity también en
`~/.agents/skills`, que ambos leen. Con la misma versión o una más nueva, Cerne usa tu copia, no descarga
nada y devuelve estado `0`. Una copia más antigua, o sin versión legible (incluida la copia de origen de
`ponytail`, que no tiene versión), se mantiene intacta y se trata como fallo, según se describe abajo.
Cerne no verifica ni actualiza copias que no instaló.

Al instalar el portafolio, las skills de terceros se instalan al final. Si la descarga falla, la
integridad no coincide o existe una copia que no se puede usar, las skills oficiales permanecen
instaladas, un aviso en stderr explica cómo reintentar y el estado es `0`. Si se piden por nombre, los
mismos fallos devuelven estado `1`. Una vez instalada e íntegra, repetir el comando no requiere red. Para
recibir solo skills oficiales, pide cada una por su nombre.

Para las skills oficiales, el comando usa el paquete `cerne-skills` incorporado en el binario, sin red, valida
manifiesto, adaptador, entrypoint y schema `cerne.context.v1` antes de copiar, y registra una
auditoría privada en `~/.cerne/audit` por cada skill instalada.

El uso inválido, incluido `generic`, variantes de mayúsculas, agente ausente o argumentos extra,
devuelve estado `2` sin auditoría ni cambios de archivos. Los fallos operativos devuelven
stderr/`1`. Reinstalar la misma versión es no-op; versiones gestionadas distintas se actualizan.
`init`, `restore` y `workflow setup` nunca instalan skills por implicación.

## `cerne git inspect`

Proporciona la superficie segura de inspección Git usada por `cerne-git-workflow`. Cerne no ejecuta
efectos Git; el agente usa los datos inspeccionados y pide confirmación antes de branch, commit,
push o Pull Request.

```sh
cerne git inspect --runtime codex --task task-1 --json
```

`inspect` es de solo lectura y devuelve schema versión 1 con `state_id` determinístico, remotes
sanitizados, branches locales, paths cambiados literales e id privado de auditoría. Los comandos de
branch, commit, push y Pull Request no están disponibles en Cerne; las operaciones Git destructivas
o fuera de alcance siguen fuera de la skill.

El éxito JSON usa stdout/estado `0`; un snapshot de workspace inválido usa stdout/estado `1`; uso
inválido usa stderr/estado `2`. Las auditorías privadas en `~/.cerne/audit` cubren solo `inspect` y
excluyen conversaciones, salida de Git, URLs remotas, tokens, contenido de archivos, cuerpo de PR y
errores brutos. La evidencia de ejecución pertenece al agente o harness, no a la auditoría de Cerne.

## `cerne workflow setup [--provider speckit|openspec] [--runtime codex|claude]`

Localiza el workspace ancestro más cercano y materializa el provider declarado en el manifiesto. No acepta ruta
ni opción de fuerza.

`--provider speckit|openspec` adopta un workflow en un workspace que no tiene uno: Cerne prepara la estructura,
la valida y solo entonces declara el provider en el manifiesto. Los documentos existentes quedan como están. El
comando se rechaza si hay otro workflow declarado, si la herramienta no está instalada o si la estructura es
parcial; en esos casos el manifiesto no cambia. Cerne no cambia un workspace de provider.

Spec Kit guarda las especificaciones en `knowledge/specs` y es dueño de `knowledge/.specify`. OpenSpec las guarda
en `knowledge/openspec/specs` y es dueño de `knowledge/openspec`.

Con `--runtime`, el workflow declarado debe ser Spec Kit
y Cerne prepara o actualiza el puente de descubrimiento en la raíz para el agente local elegido.
Cada subproceso real de provider o integración de agente crea un JSON de auditoría sanitizado en
`knowledge/runs`; no se auditan un ejecutable ausente ni un layout listo sin setup de agente. Para
que Codex descubra el puente en `.agents/skills`, inicia la sesión en la raíz del workspace Cerne, no
dentro de `source/`.

## `cerne context [--json] [--repo <nombre>]...`

Localiza el workspace ancestro más cercano e informa rutas canónicas de workspace, knowledge,
product, specs, decisions, policies, source y workflow declarado. `--json` emite el schema estable
versión 1 para skills y scripts. Informes saludables o con advertencias devuelven `0`; informes
estructuralmente inválidos siguen siendo válidos y devuelven `1`; uso inválido devuelve `2` en
stderr.

El comando solo lee metadatos estructurales. No lee contenido de repositorios ni archivos de
agente, ejecuta Git o providers, consulta remotos o ejecutables, accede a la red ni crea auditoría,
caché, instrucciones o cambios en el manifiesto.

```sh
cerne context
cerne context --json
```


Los repositorios adicionales registrados aparecen en `repositories`, cada uno con `name`, `path`,
`inside_workspace` y `selected`. Listar no es entregar: por defecto todos vienen con
`"selected": false`. `--repo <nombre>` es repetible y marca los repositorios que componen el alcance
de la tarea. Un nombre no registrado invalida el informe completo, sin producir contexto parcial. El
campo se omite cuando no hay repositorios registrados.

## `cerne doctor`

Ejecuta diez verificaciones de solo lectura desde la raíz: manifiesto, directorios de ambos
repositorios, independencia Git, aislamiento de versionado, rutas del manifiesto, directorios
obligatorios de conocimiento, Git, permisos y versión del manifiesto. Nunca repara el workspace.
Un workflow declarado añade una verificación para los estados listo, pendiente, no disponible,
desconocido, parcial o con Git anidado.

## `cerne status`

Localiza el workspace ancestro más cercano desde el directorio actual y lee ambos repositorios.
Reconoce árboles limpios o con cambios, detached HEAD y repositorios sin commits. No ejecuta fetch
ni compara con remotos.

El informe termina con la línea del próximo comando sugerido, que nunca se ejecuta:
`cerne workflow setup` cuando el workflow declarado aún no está preparado, y `cerne context --json`
en los demás casos. Usa el mismo estado de workflow que informa `cerne context --json`.

En una terminal aparecen solo los conteos distintos de cero, y el próximo paso está pensado para una persona:
`cerne setup` mientras haya algo pendiente, o el comando que abre el chat conectado.

## `cerne link <ruta> [--as <nombre>] [--replace]`

Vincula como `source` un repositorio Git local no bare con árbol de trabajo. Acepta rutas relativas,
absolutas y worktrees válidos. Knowledge y source deben ser distintos y no pueden estar anidados de
forma peligrosa. Cambiar un source ya configurado requiere `--replace`; vincular el mismo source
termina sin reescribir el manifiesto. La sustitución del manifiesto es atómica.
Cambiar el source, o un adicional, por otro repositorio elimina el origen declarado del anterior.


Con `--as <nombre>`, el repositorio se registra como **repositorio adicional** del workspace, junto
al `source`, en lugar de sustituirlo. El nombre es único en el workspace, sigue la misma regla que
el nombre de proyecto (1 a 255 caracteres ASCII, empezando por letra o dígito, admitiendo punto,
guion y guion bajo) y no puede ser `source` ni `knowledge`. Registrar el mismo nombre con la misma
ruta termina sin reescribir el manifiesto; con otra ruta exige `--replace`, que conserva la posición
de la entrada en la lista. El candidato no puede compartir historial Git con knowledge, con el
`source` ni con otro repositorio ya registrado, por lo que se rechaza un worktree de un repositorio
ya registrado. No se crea, modifica ni elimina ningún archivo del repositorio vinculado, y no se
accede a ningún remoto.

Estado 0: registrado, sin cambios o ayuda. Estado 1: fallo operativo. Estado 2: uso inválido.

## `cerne unlink <nombre>`

Elimina un repositorio adicional del manifiesto del workspace. Solo modifica
`knowledge/cerne.json`: no borra, mueve ni modifica el repositorio en disco, y no accede a remotos.
También funciona sobre un vínculo roto: así se limpia un registro cuyo directorio ya no existe.
`source` y `knowledge` se rechazan por ser repositorios propios del workspace; para cambiar el
source, usa `cerne link`.

Estado 0: eliminado o ayuda. Estado 1: nombre no registrado, nombre reservado o fallo de escritura.
Estado 2: uso inválido.

## `cerne origin <set|unset> <nombre>`

Declara o elimina el origen Git de un repositorio registrado en `knowledge/cerne.json`, para que
`cerne restore` pueda clonarlo en otra máquina. Usa `source` para el repositorio principal o el nombre de
uno adicional. `set` lee la URL del remoto `origin` en la configuración Git local del repositorio; debe
ser única, `https` o `ssh`, sin credenciales, query ni fragmento, y se rechazan las rutas locales.
`unset` no requiere que el repositorio exista en disco.

El origen es visible para quien tenga acceso al repositorio knowledge y, tras un commit, permanece en su
historial Git incluso después de `unset`. El comando nunca muestra la URL, accede a la red, modifica el
repositorio ni crea commits.

```sh
cerne origin set source
cerne origin unset frontend
```

Estado 0: actualizado, sin cambios o ayuda. Estado 1: fallo operativo. Estado 2: uso inválido.

## `cerne migrate`

Convierte el manifiesto del workspace actual del formato anterior, con el campo `source` separado, al
formato 2, en el que cada repositorio de código es una entrada de `repositories`. Solo modifica
`knowledge/cerne.json`, de forma atómica, y conserva rutas, orden y campos desconocidos. Los
repositorios de código no necesitan existir en disco, y no se usan Git ni la red. Ejecutarlo de nuevo no
cambia nada. Revisa el resultado y haz commit en el repositorio knowledge. Cerne 0.15.1 y anteriores no
leen el formato 2.

Los demás comandos que leen el manifiesto rechazan el formato anterior e indican `cerne migrate`.

Estado 0: convertido, sin cambios o ayuda. Estado 1: fallo operativo. Estado 2: uso inválido.

## `cerne triage <install <claude|codex>|uninstall <claude|codex>|on|off|accept|status>`

Hace que el chat que ya usas clasifique cada solicitud y, cuando exige trabajo en el proyecto, siga un
flujo cuyos pasos pueden cumplir otros agentes. `install` añade un hook a la herramienta de chat. Con cada
mensaje enviado dentro de un workspace Cerne, el hook entrega al agente del chat reglas breves para
clasificar la solicitud y elegir un flujo. Fuera de un workspace, o con el triaje desactivado, no añade
nada. Cerne descarta el mensaje sin leerlo ni guardarlo.

Las reglas indican al agente que atienda por sí mismo las continuaciones de la conversación, las preguntas
ajenas al proyecto y las solicitudes de no delegar. Un comando o skill explícito tampoco pasa por el
triaje, pero sus pasos que implementan o revisan código usan los roles que configuraste. Un flujo que
escribe solo comienza si pediste el cambio o aceptaste la propuesta. Las preguntas sobre el comportamiento,
los valores o las reglas del proyecto exigen investigar incluso si la respuesta parece obvia.

Si el chat acaba de encontrar la causa con evidencias y pides la corrección, va directo a la
implementación sin repetir el análisis, siempre que los archivos involucrados no hayan cambiado; la
revisión siempre ocurre. Si un agente delegado alcanza su límite de uso, el chat muestra la causa y la hora
de regreso (cuando la herramienta la informa) y ofrece asumir los roles asignados a esa herramienta por el
resto de la conversación. Nada cambia antes de que aceptes, y la configuración sigue igual; si se detuvo
mientras escribía, el chat revisa lo que quedó y no descarta nada. Al final de un flujo, el chat informa el
uso de tokens por paso delegado (o dice que el uso es desconocido).

| Chat | Archivo modificado por `install` | Qué se añade |
| --- | --- | --- |
| `claude` | `~/.claude/settings.json` | El hook; `cerne pipeline` y `cerne delegate read` se ejecutan sin preguntar; `cerne delegate write` pide aprobación |
| `codex` | `~/.codex/hooks.json` | El hook |
| `codex` | `~/.codex/rules/cerne.rules` | `cerne delegate read` se ejecuta sin preguntar; `cerne delegate write` pide aprobación |

`CLAUDE_CONFIG_DIR` y `CODEX_HOME`, cuando contienen una ruta absoluta, sustituyen a `~/.claude` y
`~/.codex`. Cerne recuerda el directorio usado por `install`, y `uninstall` y `status` lo usan sea cual sea
el valor actual; para instalar en otro directorio, desinstala antes. `install` requiere este mismo `cerne`
en el `PATH`, y repetirlo no cambia nada. **Codex ignora los hooks nuevos hasta que los apruebes:** abre
Codex, ejecuta `/hooks` y aprueba el hook de Cerne. `uninstall` elimina solo lo que Cerne añadió y se niega
si el hook o el archivo de reglas de Codex fue editado.

`on` y `off` se aplican al workspace actual en esta máquina; después de `install`, el triaje queda activado.
`status` muestra si cada chat está instalado y cuándo actuó su hook por última vez, la situación del
workspace actual y quién cumple cada rol.

`accept` lista los flujos y roles guardados en el knowledge del workspace actual y empieza a usarlos. Revisa
antes los archivos, porque se convierten en instrucciones para agentes. La aceptación vale para un workspace
en una máquina; por eso, cada persona acepta en la suya. Los cambios posteriores en esos archivos también
surten efecto, sin una nueva aceptación, y no hay ningún comando que la deshaga.

```sh
cerne triage install claude
cerne triage status
cerne triage accept
cerne triage off
cerne triage uninstall claude
```

Estado 0: hecho, sin cambios o ayuda. Estado 1: fallo operativo. Estado 2: uso inválido.

## `cerne pipeline <list|show <flujo>|role <rol>|validate>`

Muestra los flujos y roles disponibles para el triaje. Un flujo es la secuencia de pasos que atiende una
solicitud; cada paso tiene un rol, un acceso (`read` o `write`) y un objetivo. Es distinto del workflow, que
es la herramienta que produce especificaciones, como Spec Kit.

- `list` muestra los flujos y roles en uso y de dónde viene cada uno.
- `show <flujo>` muestra los pasos, quién cumple cada uno, el comando que lo delega y las indicaciones que
  sigue el agente del chat.
- `role <rol>` muestra las instrucciones de un rol.
- `validate` comprueba todos tus flujos y roles propios, globales y del workspace, aceptados o no.

| Flujo inicial | Cuándo se aplica | Pasos (rol) |
| --- | --- | --- |
| `question` | Algo que exige investigar el proyecto para responder | `analyze` (`analyst`) |
| `fix` | Algo que no funciona como debería | `investigate` (`analyst`), `implement` (`implementer`), `review` (`reviewer`) |
| `improvement` | Un cambio o añadido definido en algo que ya funciona | `define` (`analyst`), `implement` (`implementer`), `review` (`reviewer`) |
| `idea` | Una idea aún vaga, o la duda de si algo vale la pena | `assess` (`advisor`) |

Solo los pasos `implement` escriben. Para crear flujos y roles propios, añade `pipelines/<flujo>.json` y
`agents/<rol>.md` al knowledge del workspace o a `~/.cerne`. El nombre del archivo identifica la definición y
usa hasta 64 letras minúsculas, números y guiones. Para un mismo nombre, el workspace prevalece sobre el
global, y el global sobre el inicial, siempre sustituyendo la definición completa. Los del workspace se
ignoran hasta
[`cerne triage accept`](#cerne-triage-install-claudecodexuninstall-claudecodexonoffacceptstatus); los globales
no necesitan aceptación.

Un rol tiene solo `description` en el encabezado, seguida de las instrucciones. Por ejemplo,
`agents/security-reviewer.md`:

```markdown
---
description: Busca problemas de seguridad en un cambio.
---

Revisa el cambio descrito en la tarea. Para cada problema, indica el archivo, el riesgo y una corrección.
```

Un flujo tiene de 1 a 10 pasos y puede tener `next`, una lista de flujos que proponer a continuación. Por
ejemplo, `pipelines/security-check.json`:

```json
{
  "version": 1,
  "description": "El usuario pregunta si un cambio es seguro.",
  "stages": [
    { "id": "review", "agent": "security-reviewer", "access": "read", "goal": "Problemas de seguridad encontrados o aprobación" }
  ]
}
```

Se rechazan los campos desconocidos, así como los que nombran un runtime, modelo, proveedor, herramienta o
comando: quién cumple cada rol se elige en cada máquina con `cerne runtime`. Un archivo inválido bloquea solo
su propio flujo o rol, además de los flujos que usan ese rol. No se sustituye por el global ni por el
inicial.

```sh
cerne pipeline validate
cerne pipeline list
cerne pipeline show question
cerne pipeline role analyst
```

`pipeline show` lista documentos de knowledge y directorios de especificaciones que pueden aplicarse al flujo.
Antes del primer paso, pasa las rutas pertinentes con `--ref`; knowledge prevalece sobre comentarios del código.

Estado 0: éxito o ayuda. Estado 1: fallo operativo o definición inválida. Estado 2: uso inválido.

## `cerne runtime <list|models|set|unset|add|remove|block|unblock>`

Elige qué agente cumple cada rol. Codex, Claude y Antigravity son compatibles; se pueden declarar otras
herramientas. Un rol sin runtime lo cumple el propio chat. Las elecciones se guardan solo en esta
máquina, en `~/.cerne/delegation.json`, y nunca van al repositorio knowledge.

| Comando | Efecto |
| --- | --- |
| `list` | Muestra si cada runtime está disponible y quién cumple cada rol |
| `models [runtime]` | Lista los modelos informados por cada runtime o por uno indicado |
| `set <rol> <runtime> [--model <modelo>] [--effort <low\|medium\|high\|xhigh\|max>] [--workspace]` | Elige el runtime de un rol, su modelo y su nivel de esfuerzo |
| `unset <rol> [--workspace]` | Elimina la elección |
| `add <nombre> -- <comando> [argumentos]` | Declara un runtime |
| `remove <nombre>` | Elimina un runtime declarado; se niega mientras un rol lo use |
| `block <runtime>`, `unblock <runtime>` | Impide o permite un runtime en el workspace actual |

Sin argumento, `models` consulta todos los runtimes integrados y declarados; con un nombre, solo ese.
También funciona fuera de un workspace. Un runtime impedido en el workspace actual no se ejecuta. La lista
viene de cada herramienta en cada ejecución; Cerne no guarda una lista propia. No se envía ningún prompt a
un modelo ni se usa contenido del workspace, pero la herramienta puede usar la red. Cada consulta tiene un
límite de 15 segundos.

La primera columna es el nombre para copiar en `cerne runtime set <rol> <runtime> --model <nombre>`. Al
lado aparecen el nombre visible, la versión a la que corresponde un alias y cuál es el predeterminado,
cuando la herramienta los informa. Los modelos que la herramienta marca como ocultos no se muestran. Estar
en la lista no garantiza el acceso al modelo, y `runtime set` sigue aceptando cualquier nombre sin comprobar
la lista. Los runtimes declarados con `cerne runtime add` no informan sus modelos. Cuando no hay lista, el
comando indica el motivo: no instalado, impedido, no informa los modelos, tardó demasiado o falló.

```sh
cerne runtime models claude
```

```text
claude
  default  Default (claude-sonnet-4-6), default
  opus     Opus (claude-opus-5-5)
Being listed does not guarantee access. Any name is accepted in --model.
```

Sin `--workspace`, `set` y `unset` se aplican a todos los workspaces. Con él, se aplican al actual y
prevalecen. Sin `--model`, Codex usa `gpt-6-sol`; los demás usan su propio valor predeterminado.

Sin `--effort`, Codex y Claude usan `medium` con cualquier modelo. El nivel que usa Cerne prevalece
sobre el del `config.toml` de Codex y el de la variable `CLAUDE_CODE_EFFORT_LEVEL`. Antigravity usa
`medium` salvo si el nombre del modelo termina en un nivel, como `gemini-4-hydrogen-high`; entonces usa
ese nivel. `--effort` funciona con Antigravity. Si pides un nivel distinto del sufijo del modelo, se
rechaza con `runtime-effort-conflict`. En `runtime list` y `pipeline show`, un modelo Antigravity que
termina en su nivel de esfuerzo muestra ese nivel una sola vez.

Un runtime declarado es un comando que recibe la tarea, trabaja sin interacción en el repositorio del paso y
escribe la respuesta en stdout. `--` es obligatorio antes del comando, que es un nombre del `PATH` o una ruta
absoluta y se ejecuta sin shell. `{model}`, `{effort}`, `{repository}` y `{task_file}` se sustituyen en los
argumentos; sin `{task_file}`, la tarea se envía por stdin. `set` exige `--model` cuando el comando usa
`{model}` y lo rechaza en los demás casos. Solo acepta `--effort` cuando el comando usa `{effort}`; sin la
opción, `{effort}` pasa a ser `medium`. En el ejemplo, `my-tool` representa tu herramienta:

```sh
cerne runtime list
cerne runtime set analyst codex
cerne runtime set reviewer claude --model opus --effort high --workspace
cerne runtime add my-tool -- my-tool run --model '{model}' '{task_file}'
cerne runtime set implementer my-tool --model large
cerne runtime block antigravity
```

Cada runtime ofrece límites distintos, y `list` no los muestra:

| Runtime | Paso que lee | Paso que escribe | Lo que no se garantiza |
| --- | --- | --- | --- |
| Codex | Su sandbox impide escribir; puede leer otros archivos de la máquina | Su sandbox limita la escritura al repositorio; puede leer otros archivos de la máquina | `reads-not-contained` |
| Claude | Lee solo el repositorio y las referencias | Las ediciones se limitan al repositorio y se deniegan los comandos Git que escriben, pero los comandos de shell alcanzan otros archivos | Al escribir: `reads-not-contained` y `shell-writes-not-contained` |
| Antigravity | Lee archivos; los permisos que Cerne pasa a `agy` deniegan ediciones y comandos, así que como revisor no puede ejecutar `git diff` ni pruebas | Las ediciones quedan en el repositorio. Los comandos se ejecutan en el sandbox de `agy` y pueden usar la carpeta temporal del sistema. Las escrituras directas en Git se deniegan; las opciones Git antes del verbo solo las detecta Cerne en la revisión posterior al paso. | `reads-not-contained` |
| Declarado | Ningún límite garantizado | Ningún límite garantizado | `reads-not-contained` y `shell-writes-not-contained` |

`reads-not-contained` significa que el agente puede leer archivos fuera del repositorio y de las referencias;
`shell-writes-not-contained`, que los comandos que ejecuta pueden escribir fuera del repositorio. En Linux,
con `bwrap` y `socat` instalados, un paso que escribe con Claude usa un sandbox adicional, que reduce ese
alcance sin eliminarlo; sin ellos, la escritura también funciona.

Antigravity ejecuta `agy`. Instálalo e inicia sesión primero. Se comprobó con `agy` 1.5.31 real en
Linux; Windows y macOS siguen su documentación. Las copias antiguas en `~/.gemini/skills` no se usan ni
se cuentan; puedes borrarlas.

**Privacidad:** la tarea y los archivos que lee un agente pueden enviarse al proveedor de su runtime.
Usa `block` para impedir un runtime en un workspace. `agy` guarda la conversación en tu máquina, en
`~/.gemini/antigravity-cli`. Cerne no encontró ninguna opción para desactivarlo.

Estado 0: éxito o ayuda (para `models`, al menos un runtime informó modelos, o el indicado lo hizo).
Estado 1: fallo operativo (para `models`, ningún runtime informó modelos o el runtime no existe).
Estado 2: uso inválido.

## `cerne delegate <read|write> --pipeline <flujo> --stage <paso> (--task <texto> | --task-file <archivo>) [opciones]`

Ejecuta un paso de un flujo en el agente elegido para su rol, espera a que termine y devuelve el resultado.
Normalmente es el chat quien ejecuta este comando, pero también puedes ejecutarlo tú. `read` y `write` deben
corresponder al acceso del paso, que muestra `cerne pipeline show`.

| Opción | Uso |
| --- | --- |
| `--pipeline <flujo>`, `--stage <paso>` | Obligatorias; el paso que se ejecuta |
| `--task <texto>` o `--task-file <archivo>` | Exactamente una de ellas, con hasta 100.000 bytes |
| `--authorized requested` o `--authorized accepted` | Obligatoria en `write` y rechazada en `read`: pediste el cambio o aceptaste la propuesta |
| `--demand <id>` | Continúa una demanda, con el id de un resultado anterior; sin ella, comienza una nueva |
| `--repo <nombre>` | Repositorio del paso: `source` por defecto, o un repositorio adicional |
| `--ref <ruta>` | Archivo o directorio de knowledge o del repositorio del paso, sin enlaces simbólicos; puede repetirse |
| `--timeout <minutos>` | De 1 a 240; 30 por defecto |

Una demanda reúne los pasos de una solicitud y acepta como máximo dos escrituras: la implementación y una
corrección. Una escritura que comenzó y falló también cuenta. Mientras un paso escribe, ningún otro se ejecuta
en el workspace; los pasos que solo leen pueden ejecutarse a la vez.

```sh
cerne delegate read --pipeline question --stage analyze --task '¿Por qué ocurre X?'
cerne delegate write --pipeline fix --stage implement --authorized requested --task 'Corrige X.'
```

El resultado es JSON en stdout, incluso cuando el paso falla. Además del flujo, paso, rol, runtime, modelo,
nivel de esfuerzo (`effort`, ausente cuando el runtime no lo recibe) y repositorio usados, contiene `id`,
`demand`, `status`, `duration_ms`, `result` (la respuesta, con hasta 48.000 caracteres), `result_truncated`,
`error` (solo en fallos), `usage` (objeto opcional con `input_tokens`, `cached_input_tokens` — parte de
`input_tokens` — y `output_tokens`), `changes`, `violations` y `limits` (lo que el runtime no garantiza). La
entrada incluye tokens en caché para todas las herramientas. Cuando la herramienta no informa nada — como
en comandos añadidos con `cerne runtime add` o un paso de Codex interrumpido antes del final — `usage`
está ausente, lo que significa desconocido, nunca cero. Cerne no calcula precio ni mide el chat mismo.

| `status` | Significado |
| --- | --- |
| `completed` | El agente respondió y la verificación no encontró nada prohibido |
| `failed` | El agente terminó con un error o sin respuesta |
| `interrupted` | El comando fue interrumpido |
| `timed-out` | El paso alcanzó su tiempo máximo |
| `violation` | La verificación encontró algo prohibido, sea cual sea la respuesta |

Un rechazo usa stderr, con un código y sin JSON, y no se inicia ningún agente: por ejemplo, `role-unbound` (el
rol no tiene runtime), `runtime-unavailable`, `runtime-blocked`, `workspace-busy` o `retry-limit` (tercera
escritura). Después de un rechazo o de un paso que no terminó, stderr también le dice al chat cómo seguir, por
ejemplo después de un límite de uso. Un paso de revisión recibe el diff de los cambios sin commit del
repositorio cuando tiene hasta 32.000 bytes, con el contenido de los archivos nuevos que `.gitignore` no excluye.

Después de cada paso, Cerne compara knowledge y todos los repositorios registrados con su estado anterior.
`changes` lista cada archivo modificado (`changed`), borrado (`deleted`) o descartado (`discarded`, contenido
sin commit que dejó de existir). Es una violación modificar archivos en un paso que solo lee o fuera del
repositorio del paso; hacer commit, cambiar de branch, usar stash o preparar archivos para commit; cambiar
referencias, configuración o hooks de Git; o hacer push de modo que actualice las referencias locales. Las
ediciones que hagas durante el paso también entran en la comparación. Una violación se informa, nunca se
revierte. **La verificación no detecta cambios en archivos ignorados por Git ni en archivos fuera de los
repositorios registrados.**

**Auditoría:** cada paso tiene un registro privado en `~/.cerne/audit`, con workspace, flujo, paso, rol,
acceso, runtime, modelo, nivel de esfuerzo, repositorio, referencias, autorización, estado, uso (cuando se
informa), archivos modificados, violaciones, las llamadas a herramientas del delegado (la herramienta, el
archivo, la carpeta o el glob que tocó y el tamaño de la respuesta; los patrones de búsqueda y los comandos de
shell no se registran, y los pasos de Codex registran solo el tipo de cada llamada) y horas. La tarea y la respuesta nunca se registran. Si no se
puede crear el registro, el agente no se inicia.

Estado 0: completado o ayuda. Estado 1: rechazado, no completado o con un registro de auditoría incompleto.
Estado 2: uso inválido.

## `cerne uninstall [--dry-run|--yes]`

Elimina Cerne de este ordenador: el hook y los permisos en los chats, las skills instaladas para todos los
proyectos, `~/.cerne` y el programa, en este orden. Muestra la lista y pregunta antes; rechazar termina con
estado 0. `--dry-run` solo muestra la lista, y `--yes` no pregunta. Fuera de un terminal, uno de ellos es
obligatorio.

Siempre se conservan: los proyectos, las skills que Cerne no instaló, las skills que cambiaste y los archivos
de `~/.cerne` que Cerne no creó. Tus propios flujos y roles, y las skills de otra versión de Cerne, solo se
eliminan si lo aceptas en el terminal. En Windows, o cuando el `cerne` de `PATH` es un enlace simbólico, el
programa queda para que lo borres. Un fallo termina con estado 1 y conserva el programa. Un paso delegado no
puede ejecutar este comando.

## `cerne completion <bash|zsh>`

Imprime en stdout un script de completion de shell que completa los nombres de subcomando de `cerne`,
además de la segunda palabra de `config` (`set`/`get`/`unset`), `skill` (`install`), `workflow`
(`setup`), `git` (`inspect`), `origin` (`set`/`unset`), `triage`
(`install`/`uninstall`/`on`/`off`/`accept`/`status`), `pipeline` (`list`/`show`/`role`/`validate`),
`runtime` (`list`/`models`/`set`/`unset`/`add`/`remove`/`block`/`unblock`) y `delegate` (`read`/`write`).
Después de `origin set` u `origin unset`, sugiere solo `source` (el repositorio principal). También
completa un tercer y, cuando aplica, un cuarto nivel en los demás puntos de vocabulario cerrado:
`language` después de `config set|get|unset`; el runtime (`codex`/`claude`/`antigravity`) después de
`skill install`, y el nombre de la skill después de eso (según el runtime elegido — `cerne-context`,
`cerne-product-discovery`, `cerne-git-workflow`, `repo-polish` y `ponytail` para `codex`/`claude`;
`cerne-git-workflow`, `repo-polish` y `ponytail` para `antigravity`); y el runtime después de la flag `--runtime`
en `workflow setup --runtime` y `git inspect --runtime`. Para el triaje, sugiere `codex` y `claude`
después de `triage install|uninstall`; los flujos iniciales después de `pipeline show`; los roles
iniciales después de `pipeline role` y `runtime set|unset`; y `codex`, `claude` y `antigravity` después
de `runtime models`, `runtime block|unblock` y `runtime set <rol>`. Tus propios flujos y roles y los runtimes declarados
no se sugieren, porque la completion no lee archivos. Otras flags y argumentos libres (rutas, nombres
de proyecto) no se completan. En zsh, el ítem resaltado en la lista de sugerencias muestra una
descripción de una línea en el idioma efectivo de la invocación; bash no tiene descripción por ítem en
su API de completion. Cárgalo en la sesión actual con `eval "$(cerne completion bash)"` o `eval
"$(cerne completion zsh)"`; para persistirlo, agrega la misma salida al archivo de inicio de tu shell
(`~/.bashrc` o `~/.zshrc`) tú mismo — Cerne nunca escribe en ese archivo. No requiere un workspace
inicializado. Un shell no soportado o ausente falla como uso inválido con status 2.

<!-- END AUTO-GENERATED -->
