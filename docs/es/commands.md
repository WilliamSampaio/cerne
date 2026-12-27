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

## `cerne init <project-name> [--source <carpeta> | --clone <origen>] [--workflow ... [--runtime ...]]`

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

Sin `--source` ni `--clone`, init crea solo `knowledge`; registra los repositorios de código después
con [`cerne link`](#cerne-link-carpeta---as-nombre---replace).

`--source <carpeta>` vincula un working tree local existente, con el nombre de la carpeta, sin
modificarlo. `--clone <origen>` clona en `<raíz>/<nombre>`, donde el nombre es el último tramo del
origen sin `.git`. Un nombre fuera de la regla, o `knowledge`, es uso inválido (estado `2`) antes de
cualquier efecto. `--clone` rechaza HTTP, `git://`, `ext::`, helpers desconocidos, valores similares a
opciones, credenciales incrustadas, query y fragmento antes de ejecutar Git. La autenticación, las
redirecciones y los filtros de checkout siguen el comportamiento de Git; Cerne desactiva los prompts
controlables, pero los helpers externos aún pueden fallar o actuar fuera del control portable del CLI.
El clon no añade depth, branch, submódulos, LFS, push ni fetch extra. Cualquiera de las opciones puede
combinarse con `--workflow`; siguen siendo exclusivas.

En ambos casos, un remoto `origin` con una única URL `https` o `ssh` sin credenciales se guarda en el
manifiesto, como hace `cerne link`. La salida dice que el origen se registró y nunca lo muestra.

Cada clon iniciado crea primero una auditoría saneada en `knowledge/runs/source-clone.json`. Un fallo
anterior al clon deshace el intento. Un fallo posterior conserva knowledge y la auditoría, elimina solo
el staging privado de Cerne e informa un workspace incompleto. La promoción nunca reemplaza una carpeta
concurrente; si falla la auditoría final tras la promoción, el clon válido permanece.

## `cerne restore <origen-knowledge> [--use-declared-origins]`

Clona knowledge, lee `cerne.json` y luego clona en `<raíz>/<nombre>` cada repositorio que tiene
`origin` y no tiene `path`. Los repositorios con `path`, o sin origen, no se clonan: aparecen al final
con el comando `cerne link` que los registra de nuevo. Todo destino debe estar ausente. Se rechazan y
nunca se reemplazan layouts existentes, concurrentes, solapados, con enlaces simbólicos, parciales,
con workflow desconocido o sin independencia. Un workflow declarado como listo o pendiente se
conserva, pero nunca se ejecuta.

En una terminal, antes del primer clon de código, restore muestra en stderr el nombre, el origen y el
destino de cada repositorio y pide confirmación. Solo `y`, `yes`, `s` o `sim` lo autorizan; cualquier
otra respuesta, fin de la entrada o interrupción en el prompt cancela y deshace. Sin terminal,
`--use-declared-origins` es obligatorio; sin él el comando es uso inválido, estado `2`, y no se accede
a ningún repositorio. Las antiguas opciones `--source` y `--clone` se eliminaron y terminan con estado
`2` y una explicación.

```sh
cerne restore git@host:org/knowledge.git
cerne restore git@host:org/knowledge.git --use-declared-origins
```

Los orígenes declarados deben ser `https` o `ssh` sin credenciales, query ni fragmento. Si falla algún
clon, se deshace todo el restore. Se rechaza un knowledge cuyo manifiesto usa un formato anterior al 3;
consulta la [solución de problemas](troubleshooting.md#el-manifiesto-usa-un-formato-antiguo).

Cada intento válido inicia antes de Git un registro privado y saneado en `~/.cerne/audit`. Quedan
fuera orígenes, credenciales, salida de Git, argumentos, entorno y rutas absolutas de repositorios.
La autenticación y las redirecciones del clon siguen a Git. El fallo deshace solo los artefactos cuya
identidad aún pertenece al intento; repetir el comando es la recuperación admitida: no hay modo de
reanudación. Éxito y ayuda usan stdout y estado `0`; los fallos operativos, incluido un origen inválido
en el manifiesto, usan stderr y estado `1`; el uso inválido usa stderr y estado `2`. Restore autoriza
solo los clones confirmados: ningún setup de workflow, agente, push, merge, fetch extra, submódulo,
instalación, publicación ni deploy.

## `cerne skill install <codex|claude|antigravity> [cerne-context|repo-polish|ponytail] [--global]`

Sin argumento de skill, instala todo el portafolio compatible. Codex y Claude reciben `cerne-context`.
Todos los agentes reciben también las skills de terceros `repo-polish` y `ponytail`. Con argumento de skill, instala exactamente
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

[`repo-polish`](https://github.com/WilliamSampaio/repo-polish) (versión 0.1.2, MIT) evalúa la presentación
de un repositorio GitHub; para usarla se necesita Python 3.11+, Git e internet.
[`ponytail`](https://github.com/DietrichGebert/ponytail) (versión 5.4.0, MIT) cambia cómo el agente escribe código: solo en este proyecto por defecto, en todos con `--global`. Solo se instalan la skill principal
y la licencia, no los hooks, comandos ni otras skills de ese proyecto. Di `"stop ponytail"` para
desactivarla en una conversación; borra su carpeta de skill para quitarla, e instala el portafolio de nuevo
para traerla de vuelta.

Este comando no toma del binario ninguna de las dos skills de terceros: Cerne las descarga con Git, sin usar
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
dentro de un repositorio de código.

## `cerne context [--json] [--repo <nombre>]...`

Localiza el workspace ancestro más cercano e informa rutas canónicas de workspace, knowledge,
product, specs, decisions, policies, cada repositorio registrado y workflow declarado. `--json` emite el schema estable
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


Los repositorios registrados aparecen en `repositories`, cada uno con `name`, `path`,
`inside_workspace` y `selected`. Listar no es entregar: por defecto todos vienen con
`"selected": false`. `--repo <nombre>` es repetible y marca los repositorios que componen el alcance
de la tarea. Un nombre no registrado invalida el informe completo, sin producir contexto parcial. El
campo se omite cuando no hay repositorios registrados. El campo `source` está obsoleto: solo se rellena
cuando el workspace tiene exactamente un repositorio, y vale `null` en los demás casos. Lee
`repositories`.

## `cerne doctor`

Ejecuta verificaciones de solo lectura desde la raíz: lectura y formato del manifiesto,
independencia Git, aislamiento de versionado, rutas del manifiesto, directorios obligatorios de
conocimiento, Git, permisos y versión del manifiesto, más una verificación por repositorio
registrado (existe, es la raíz de su propio Git, está en la raíz del workspace con su nombre o fuera
del workspace, y tiene una ruta portable). Un workflow declarado añade una verificación para los
estados listo, pendiente, no disponible, desconocido, parcial o con Git anidado. Nunca repara el
workspace.

## `cerne status`

Localiza el workspace ancestro más cercano desde el directorio actual y lee knowledge y cada
repositorio registrado.
Reconoce árboles limpios o con cambios, detached HEAD y repositorios sin commits. No ejecuta fetch
ni compara con remotos. Cuando el remoto `origin` de un repositorio falta en el manifiesto o difiere de
él, status muestra una advertencia en stderr con el comando `cerne link` que lo registra; la dirección
nunca aparece y el manifiesto nunca se escribe.

El informe termina con la línea del próximo comando sugerido, que nunca se ejecuta:
`cerne workflow setup` cuando el workflow declarado aún no está preparado, y `cerne context --json`
en los demás casos. Usa el mismo estado de workflow que informa `cerne context --json`.

En una terminal aparecen solo los conteos distintos de cero, y el próximo paso está pensado para una persona:
`cerne setup` mientras haya algo pendiente, o el comando que abre el chat conectado.

## `cerne link <carpeta> [--as <nombre>] [--replace]`

Registra en el workspace un repositorio Git local no bare con árbol de trabajo. Acepta rutas
relativas, absolutas y worktrees válidos. El nombre es el de la carpeta, o el valor de `--as`: único
en el workspace sin distinguir mayúsculas, de 1 a 255 caracteres ASCII que empiezan por letra o dígito
(se permiten punto, guion y guion bajo) y distinto de `knowledge`.

Dentro del workspace, la carpeta debe estar en la raíz y llevar el nombre del repositorio; el
manifiesto guarda entonces solo el nombre. Fuera del workspace, la ubicación se guarda en `path`,
relativa a la raíz del workspace siempre que la plataforma lo permita.

Si el remoto `origin` es una única URL `https` o `ssh` sin credenciales, query ni fragmento, se guarda
como `origin`, para que `cerne restore` pueda clonar el repositorio en otra máquina. Quien tenga acceso
al repositorio knowledge puede verlo. La salida dice que el origen se registró y nunca muestra la URL.
Un remoto con credenciales, formato no admitido o más de una URL genera una advertencia y no se guarda
nada. Vincular de nuevo el mismo repositorio actualiza el origen; así se registra un remoto cambiado.

Registrar otra carpeta con un nombre ya usado requiere `--replace`, que conserva la posición de la
entrada en la lista. El candidato no puede compartir historial Git con knowledge ni con otro
repositorio registrado, por lo que se rechaza un worktree de un repositorio registrado. Solo cambia
`knowledge/cerne.json`, de forma atómica; el repositorio no se toca y no se accede a ningún remoto.

Estado 0: registrado, sin cambios o ayuda. Estado 1: fallo operativo. Estado 2: uso inválido.

## `cerne unlink <nombre>`

Elimina un repositorio del manifiesto del workspace. Cambia solo `knowledge/cerne.json`: no borra,
mueve ni modifica el repositorio en disco, y no accede a remotos. Funciona también sobre un vínculo
roto: así se limpia un registro cuyo directorio ya no existe. `knowledge` se rechaza.

Estado 0: eliminado o ayuda. Estado 1: nombre no registrado, nombre reservado o fallo de escritura.
Estado 2: uso inválido.

## Comandos eliminados: `cerne origin` y `cerne migrate`

Ambos se eliminaron en la 0.23.0 y terminan con estado 2 y una explicación. `cerne link`, `cerne init`
y `cerne restore` ahora registran el origen; para actualizarlo, ejecuta `cerne link <carpeta>` de
nuevo. Para convertir un manifiesto antiguo, reescribe `knowledge/cerne.json` en el formato 3 como se
describe en la [solución de problemas](troubleshooting.md#el-manifiesto-usa-un-formato-antiguo).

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
| `--repo <nombre>` | Repositorio del paso; opcional cuando el workspace tiene exactamente uno, obligatorio con dos o más (estado 2 sin él) |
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

## `cerne agent` (experimental)

`cerne agent login` inicia **Continue with ChatGPT** en el navegador de este equipo. Las solicitudes
elegibles usan el plan ChatGPT y comparten su límite con otras aplicaciones. `cerne agent models` lista los
modelos y los roles que usan cada uno. `cerne agent logout` intenta revocar la
conexión y borra los tokens.

`cerne agent` inicia una conversación en la terminal. `cerne agent --prompt "tarea" --model SLUG` ejecuta
una tarea; `--json` devuelve un resultado estructurado. `cerne agent sessions` enumera sesiones y
`cerne agent --resume ID` continúa una. `--repo NOMBRE` elige un repositorio registrado. Sin esa opción,
se usa el repositorio en el que estás; en la raíz del workspace, el único repositorio o la propia raíz si
hay varios. Fuera de un workspace, se usa la carpeta actual.

Leer archivos no requiere aprobación. Para editar y ejecutar shell en la terminal, `y` aprueba una vez,
`a` permite la herramienta durante la sesión y Enter o `n` rechaza. `--prompt` no pregunta; usa
`--allow edit,shell` para autorizar antes de ejecutar. `--allow shell` permite comandos de shell que empiezan
en la carpeta de trabajo, pero pueden acceder a otras rutas permitidas al usuario: úsalo solo con tareas de confianza. `--max-steps N` limita las solicitudes
al modelo por turno, para cada agente (1–200; predeterminado 50).

**La vista en la terminal.** En una terminal, `cerne agent` escribe la conversación en la propia terminal: la rueda
del ratón, la selección y la copia funcionan como siempre, y la conversación queda al salir. Tus mensajes tienen una
barra a la izquierda; cada llamada a una herramienta del agente principal aparece como `⏺ herramienta(argumento)`, con
el resultado en una línea bajo `⎿`; los equipos y subagentes aparecen al empezar y al terminar, con llamadas, tokens y
tiempo; cada respuesta termina con el agente, el modelo, el tiempo y los tokens. Mientras algo trabaja, una línea sobre
la entrada dice quién trabaja, desde hace cuánto y cuántos tokens gastó, con los subagentes en ejecución y sus últimas
llamadas debajo; durante un flujo, el tablero también aparece ahí. Las preguntas (aprobación de herramientas y sitios,
el plan, pausas del flujo) se abren en su propio cuadro con opciones numeradas: `↑`/`↓` o el número, luego `Enter`;
mientras una está abierta, nada de lo que escribes llega a la conversación. `Enter` envía; `Shift-Enter` (en
terminales con el protocolo de teclado de kitty), `Alt-Enter`, `Ctrl-J` o una `\` al final de la línea seguida de
`Enter` empiezan una línea nueva; la entrada crece hasta un tercio de la ventana. `↑` y `↓` recuperan lo que enviaste
desde que la abriste. `/` lista los comandos y `?` los atajos. Los comandos: `/help`; `/status` (rol, modelo, carpeta, sesión); `/usage` (tokens por agente, caché,
presupuesto); `/model` lista los modelos y `/model SLUG` cambia el modelo del agente principal desde el siguiente
mensaje, también en `--resume`; `/agents` muestra el modelo y el esfuerzo de cada rol y los cambia; `/connect`
conecta ChatGPT o un proveedor con clave de API; `/teams` y `/flows` listan el catálogo; `/compact` resume la conversación
más antigua antes del siguiente mensaje; `/copy` copia la última respuesta por el portapapeles de la terminal (OSC 52);
`/new` cierra la sesión y empieza otra con el siguiente mensaje; `/resume` lista las sesiones recientes y `/resume ID`
abre una conversación (una sesión de equipo o de flujo se reanuda con `cerne agent --resume ID`); `/board`,
`/task STEP` y `/stop` durante un flujo; `/exit`. `$NOMBRE texto` envía la skill instalada NOMBRE
(`.agents/skills` del proyecto, luego `~/.agents/skills`, luego la `ponytail` integrada) junto con el mensaje, a cualquier rol; `$NOMBRE` solo la
guarda para el siguiente mensaje. `$` lista las skills, y `/help` también; un `$nombre` en minúsculas que no existe da
error y no llega al modelo. `--prompt '$NOMBRE texto'` también funciona, con comillas simples para que el shell conserve
el `$`. La sesión guarda la skill tal como se
envió, así que `--resume` no depende del archivo. `Esc` o `Ctrl-C` interrumpe el turno o rechaza la pregunta abierta; un segundo `Ctrl-C` sale. Los colores
siguen el tema de la terminal y `NO_COLOR` los apaga. `--plain`, `--json`, `--prompt`, `TERM=dumb` o una salida que
no es terminal mantienen el texto línea a línea.

**El CEO.** Sin `--role`, `--team` ni `--flow`, `cerne agent` conversa con el CEO, un rol integrado que solo lee y
propone. Para cada pedido responde directamente, o llama a `propose` con un equipo del catálogo para una tarea
acotada, o un flujo (del catálogo, o compuesto cuando ninguno sirve) para trabajo por etapas, con objetivo, criterios
verificables y el motivo. La propuesta se muestra para aprobarla: `[a]` aprobar, `[e]` ajustar (su texto vuelve al
CEO, hasta 5 revisiones) o `[r]` rechazar. Un equipo cuyos roles solo leen empieza enseguida; un equipo que escribe
pregunta `[y/N]`. Sin terminal, la sesión se pausa con `pause.reason: plan_approval` (código 2) y
`cerne agent --resume ID --approve-plan` la ejecuta; el trabajo que edita archivos necesita entonces `--allow edit`, ya que nadie puede aprobar sus
ediciones, o se detiene con `agent-approval-unavailable` y la propuesta sigue pendiente. El CEO nunca recibe `edit_file`, `shell` ni `delegate`; el equipo
o flujo aprobado hace el trabajo, con las aprobaciones habituales. `--budget N` limita la sesión, y el flujo recibe el
menor entre él y el presupuesto de la propuesta. El resultado JSON añade `mode` (`answer`, `team` o `flow`) y, en
equipo y flujo, la `proposal`. Hasta la spec 039 el valor predeterminado era el agente único `assistant`; use
`--role assistant` para él.

**Investigación, Council y decisiones.** Antes de proponer, el CEO puede llamar a `ask_research`: el rol integrado
`researcher` lee el código y, con `web_fetch`, páginas públicas, y devuelve un dosier de hechos con fuentes, lo que va
en su contra y los vacíos, nunca una recomendación (hasta 2 rondas por decisión). `ask_council` entrega un dosier al
equipo integrado `council` (`pragmatist`, `skeptic`, `user-advocate`), una opinión de cada uno. `decide` registra la
elección con el dosier y las opiniones en que se apoya; la propuesta cita sus decisiones y el equipo o flujo aprobado
las recibe. Los roles con `web: true` leen páginas con `web_fetch`; cada sitio se pregunta una vez por sesión y, sin
terminal, se permiten sitios con `--allow-host SITIO` (repetible) o todos con `--allow-web`. **Riesgo de
`--allow-web`:** el modelo puede leer cualquier sitio público, una página puede traer instrucciones escritas para
desviarlo, y una URL puede llevar texto de la sesión a ese sitio. Las entregas llegan al CEO como datos y nada empieza
sin su aprobación, pero prefiera `--allow-host` cuando conozca los sitios.

**Durante y después de un flujo propuesto por el CEO.** Un flujo compuesto también ofrece `[s]` aprobar y guardar, que
lo escribe en `~/.cerne/agent/flows/NOMBRE.yaml` y nunca sobre un archivo existente; tras tres composiciones inválidas
el CEO vuelve a `generic`. Mientras el flujo corre, escriba un mensaje para hablar con el CEO; puede proponer un cambio
en las etapas que aún no empezaron, aplicado solo si responde `y`. Cuando una tarea falla dos veces o queda bloqueada,
el CEO decide primero (repetir una vez por etapa, o responder con lo que leyó); toda otra pausa es suya, y el CEO
recomienda una opción. Al final, el CEO resume lo entregado, lo pendiente y lo que recomienda (`summary` y `decisions`
en el JSON). `--resume` reconstruye la conversación, la propuesta pendiente, las decisiones y el tablero; la propuesta
grabada vale aunque el catálogo haya cambiado, y una llamada cortada por una caída vuelve al CEO como interrumpida.

**Roles y subagentes.** Un rol es un archivo Markdown con una cabecera corta: `description` (obligatorio),
`access` (`read`, `run` o `write`; predeterminado `read`)
y `skills`, seguida de las instrucciones. Cerne busca roles en `.cerne/roles` (en la raíz del
workspace, dentro de un workspace Cerne), luego en `~/.cerne/agent/roles` y por último entre los integrados
`assistant`, `explorer` y `reviewer`; gana el primero encontrado. `cerne agent roles [--json]` los lista y
explica los archivos inválidos. `--role NOMBRE` abre la sesión en un rol (predeterminado `assistant`); las
herramientas por encima del acceso del rol no se ofrecen al modelo.

**Skills siempre activas.** `cerne agent skills [--json]` lista las skills con su origen, tamaño y si están siempre
activas. `cerne agent skills --always NOMBRE` pone una skill en las instrucciones de todo agente con `access: write`, en
la conversación, en los equipos y como subagente, en todos los proyectos; `--never NOMBRE` la quita. La elección queda en
`~/.cerne/agent/skills.json` y vale desde la próxima sesión; una conversación reanudada mantiene lo que tenía al empezar.
La skill va en cada solicitud, así que cuesta su tamaño en tokens de entrada cada vez; el inicio de la sesión y `/status`
la muestran. Una skill del mismo nombre en el proyecto vale antes que la tuya, y la tuya antes que la integrada. Ninguna
está siempre activa por defecto. El binario incluye [`ponytail`](https://github.com/DietrichGebert/ponytail) 5.4.0, de
DietrichGebert, sin cambios y con su licencia MIT; sus comandos `/ponytail` no existen aquí: pide otro nivel en la
conversación.

El agente puede entregar una tarea a un subagente con la herramienta `delegate`. El subagente solo ve su rol y
la tarea, nunca recibe más acceso del que permiten el rol, quien llama o la solicitud, y devuelve un resumen de
hasta 8 KiB. Las llamadas de una misma respuesta se ejecutan en paralelo. Las preguntas de aprobación muestran
el rol y el nivel de quien pide; `a` permite la herramienta solo para ese agente y `--allow` vale para todos.
Ctrl-C detiene a todos los agentes. Límites por sesión: `--max-depth` (1–3, predeterminado 2), `--max-agents`
trabajando a la vez (1–16, predeterminado 4) y `--subagent-timeout` (1m–2h, predeterminado 15m). Una sesión
reanudada mantiene su rol y sus límites y marca los subagentes interrumpidos sin ejecutarlos de nuevo.

**Equipos.** Un equipo es un archivo YAML con `description`, `capabilities`, `coordination` y sus
miembros: `leader` (un rol `leader` que delega solo en los `roles` del equipo), `single` (un rol en `roles`)
o `script` (`steps`, cada uno con `role` e `instruction`, ejecutados en orden, cada uno con el resultado
anterior). La lista opcional `skills` añade skills a todos los miembros. Los equipos vienen de
`.cerne/teams`, luego de `~/.cerne/agent/teams`, luego de los integrados `explore`, `plan`, `implement-review` y `review`;
`cerne agent teams [--json]` los lista y explica los archivos inválidos. `cerne agent --team NOMBRE --prompt
OBJETIVO` ejecuta un equipo, con `--criteria` (hasta 20) e `--input` (hasta 20) repetibles. El equipo no
puede cambiar la tarea. El agente que cierra el equipo llama a `deliver` una vez, con estado (`completed`,
`returned`, `blocked` o `failed`), resumen, artefactos, una evidencia por criterio y pendientes. Una entrega
inválida se devuelve hasta dos veces; después, el equipo falla. `completed`, `returned` y `blocked` salen con
0; `failed` sale con 1. Un agente también puede llamar a un equipo con `delegate`, usando `team` en lugar de
`role`. Reanudar una sesión de equipo muestra su entrega, o `failed` si fue interrumpida, y no vuelve a
ejecutar el equipo.

Los flujos encadenan equipos en etapas. Un flujo es YAML (`name`, `version`, `description`, `when_to_use`,
`limits` opcional con `returns` y `budget` en tokens, y hasta 30 `steps`). Cada etapa tiene `requires` con
una capacidad, un `deliverable` y, si hace falta, `depends_on`, `returns_to` con `max_returns` y
`approval: user`. Los flujos vienen de `.cerne/flows`, luego de `~/.cerne/agent/flows`, luego del integrado
`generic` (entender, planificar, ejecutar, verificar); `cerne agent flows [--json]` los lista y explica los
archivos inválidos. Una capacidad usa el equipo asociado con `cerne agent bind CAPACIDAD EQUIPO` o, sin
asociación, el único equipo que la declara; con varios candidatos, el terminal pregunta y guarda la elección,
y sin terminal el comando sale con 2 e indica el `bind`. `bind --unset CAPACIDAD` quita una elección y
`bind --list [--json]` las muestra; se guardan en `~/.cerne/agent/bindings.json`.

`cerne agent --flow NOMBRE --prompt OBJETIVO` ejecuta el flujo: las etapas empiezan cuando terminan sus
dependencias, una etapa puede devolver el trabajo a una anterior y el tablero se redibuja en stderr (una
línea por cambio sin terminal). Mientras corre, `/board` muestra el tablero, `/task ETAPA` muestra la tarea
más reciente de la etapa y `/stop` detiene el flujo. El flujo se pausa cuando las devoluciones llegan al
límite, una etapa falla dos veces, un equipo queda bloqueado, se acaba el presupuesto o una etapa espera
aprobación; el terminal pregunta con opciones numeradas. Sin terminal, el flujo termina `paused` y sale con
2; `--resume ID` lo continúa, y `--approve ETAPA` y `--retry-interrupted` responden por adelantado a
aprobaciones y a etapas de escritura interrumpidas. `--budget N` fija el presupuesto en tokens; el flujo
avisa al 80%. Códigos: 0 `completed` o detenido, 1 `failed`, 2 `paused`, 130 interrumpido.

**Conectar en la conversación.** `/connect` lista ChatGPT, los proveedores con clave de API y su estado, y permite añadir
otro por nombre y URL. ChatGPT abre el navegador y también muestra la dirección; `Esc` detiene la espera. La clave que
escribes aparece solo como puntos y se guarda solo si el proveedor la acepta; si la rechaza, se pregunta otra vez. La conversación abierta puede usar los
modelos nuevos enseguida. Al elegir un proveedor conectado puedes cambiar la clave (o iniciar
sesión otra vez) o quitar la conexión: Cerne nombra antes los roles que lo usan y conserva sus elecciones para cuando lo
conectes de nuevo. Una clave que viene de una variable de entorno se quita en tu shell. En una terminal sin nada
conectado, `cerne agent` empieza en este menú y, tras la primera
conexión, pregunta los modelos de los roles. Con `--plain`, las mismas preguntas son texto numerado. Fuera de una
terminal, sin conexión, sigue terminando con código 4.

**Claves de API.** Además de ChatGPT, el agente usa proveedores a los que se accede con una clave de API.
`cerne agent connect nvidia` conecta la API de NVIDIA, compatible con la de OpenAI; `cerne agent connect anthropic`
conecta la API de Anthropic (si el SDK de Anthropic ya encuentra una credencial, como `ANTHROPIC_AUTH_TOKEN` o un
perfil de `ant auth login`, se usa y no se pide ninguna clave). `cerne agent connect NOMBRE --base-url URL` añade
cualquier otro proveedor compatible con OpenAI; la URL debe usar `https`, salvo en `localhost` o `127.0.0.1`. La
clave se lee sin eco en un terminal, o de una línea de la entrada estándar, nunca de un argumento; se comprueba con
la lista de modelos del proveedor, o con una solicitud de un token si esa lista es pública, y solo se guarda en `~/.cerne/agent/keys/NOMBRE` si es aceptada.
`NVIDIA_API_KEY`, `ANTHROPIC_API_KEY` y `CERNE_<NOMBRE>_API_KEY` (mayúsculas, `-` como `_`), si están definidas,
valen en lugar de la clave guardada. Las claves nunca llegan a la herramienta `shell`, al registro de la sesión ni a
la salida. `cerne agent disconnect NOMBRE` borra lo que Cerne guardó.

Elija un modelo de un proveedor con clave como `PROVEEDOR:SLUG`, por ejemplo `--model nvidia:nvidia/nemotron-…` o
`cerne agent models --set anthropic:claude-sonnet-5-6 --role explorer`; un slug sin prefijo es de ChatGPT.
`cerne agent models` lista todos los proveedores conectados y avisa de uno que falle sin ocultar los demás. ChatGPT
solo se exige cuando un modelo en uso es suyo. Las solicitudes a Anthropic usan caché de prompt, razonamiento
adaptativo cuando el modelo lo ofrece y el esfuerzo del rol; el resultado `--json` añade `cache_read_input_tokens` y `cache_creation_input_tokens`, y `usage_known: false`
cuando un proveedor no informó el uso. Un rechazo del modelo termina con `agent-model-refused` (código 1).

**Un modelo por rol.** Cada rol usa el modelo y el esfuerzo que eliges, en `/agents` o con
`cerne agent models --set SLUG --role NOMBRE [--effort low|medium|high|default]`. `default` deja el esfuerzo al
proveedor; un modelo que no acepta esfuerzo rechaza los demás. Cerne puede recomendar un esfuerzo, pero nunca elige por
ti. Si un rol necesario no tiene modelo, se pregunta en el momento; un script termina con `agent-role-without-model`
(código 2) y el comando que hay que ejecutar. `--model SLUG [--effort NIVEL]` vale solo para esta sesión: sirve al agente
principal y a los roles sin modelo. En `/agents`, la última opción de la lista de modelos deja el rol sin modelo, y la última de la lista de roles pide a un modelo que elijas una recomendación para
todos los roles, con modelos de los proveedores que permitas: una sola solicitud, que gasta tokens y envía solo los nombres y descripciones de los roles y la lista de
modelos. Aceptas todas, algunas o ninguna.

Las credenciales y sesiones se guardan en archivos privados en `~/.cerne/agent` y se eliminan con
`cerne uninstall`. Gestiona el uso del plan en https://chatgpt.com/settings/usage.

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
(`setup`), `triage`
(`install`/`uninstall`/`on`/`off`/`accept`/`status`), `pipeline` (`list`/`show`/`role`/`validate`),
`runtime` (`list`/`models`/`set`/`unset`/`add`/`remove`/`block`/`unblock`) y `delegate` (`read`/`write`).
También completa un tercer y, cuando aplica, un cuarto nivel en los demás puntos de vocabulario cerrado:
`language` después de `config set|get|unset`; el runtime (`codex`/`claude`/`antigravity`) después de
`skill install`, y el nombre de la skill después de eso (según el runtime elegido — `cerne-context`,
`repo-polish` y `ponytail` para `codex`/`claude`;
`repo-polish` y `ponytail` para `antigravity`); y el runtime después de la flag `--runtime`
en `workflow setup --runtime`. Para el triaje, sugiere `codex` y `claude`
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
