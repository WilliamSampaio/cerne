# Cerne

[![Pruebas](https://github.com/WilliamSampaio/cerne/actions/workflows/test.yml/badge.svg)](https://github.com/WilliamSampaio/cerne/actions/workflows/test.yml)
[![Licencia: MIT](https://img.shields.io/badge/licencia-MIT-blue.svg)](LICENSE)

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · **Español**

[Documentación para usuarios](docs/es/getting-started.md)

Cerne es una CLI open source que mantiene el conocimiento privado de un proyecto (decisiones de
producto, especificaciones, políticas) en un repositorio Git y su código fuente en otros, para que las
personas y los agentes de IA de programación trabajen con el mismo contexto sin mezclar ambos. Desde
Claude Code o Codex, también puede clasificar lo que pides y entregar cada paso al agente que elegiste.

Un workspace de Cerne comienza con dos repositorios Git independientes y puede registrar más
repositorios de código:

- **knowledge** — intención del proyecto, información del producto, especificaciones, decisiones,
  políticas y registros de ejecución; normalmente privado;
- **source** — código fuente de la aplicación.

## Inicio rápido

En Linux y macOS (en Windows, consulta [Instalación](#instalación)):

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
```

Después, ejecuta `cerne setup` dentro del repositorio Git de tu proyecto, o en cualquier carpeta para un
proyecto nuevo. Si no se encuentra `cerne`, añade `~/.local/bin` a tu `PATH`.

```console
$ cd mi-app
$ cerne setup
...
? Apply? [y/N] › y

✓ Create the workspace
✓ Connect Claude Code
✓ Install the skills for Claude Code

✓ Everything is ready.
› cd ../mi-app-workspace && claude  open the chat and ask for something
```

El ejemplo muestra la salida en inglés, omite las preguntas y la lista de cambios y acorta la ruta.

El asistente hace como máximo cinco preguntas, cada una con una sugerencia que aceptas con Enter: dónde
está el código, dónde crear el workspace, qué chat usas, quién escribe el código y si quieres un workflow
de especificación. Muestra todos los cambios antes de pedir una única confirmación y termina con el comando
que abre el chat. Tu repositorio de código se vincula, sin moverlo ni cambiarlo.
[Primeros pasos](docs/es/getting-started.md) va de la instalación a la primera solicitud.

Ejecuta `cerne setup` de nuevo en un workspace existente para completarlo o para actualizarlo después de
instalar una versión nueva de Cerne. `cerne` por sí solo muestra la situación y el próximo paso.

### Qué crea

```text
mi-app-workspace/
├── knowledge/        repositorio Git privado
│   ├── cerne.json    identifica el proyecto y sus repositorios
│   ├── product/  specs/  decisions/  policies/  runs/
│   └── README.md
└── source/           solo sin --source; con él, tu repositorio queda donde está
```

Los repositorios son independientes, y la raíz del workspace no es uno de ellos. `knowledge/README.md`
explica las colecciones. Cerne no crea commits ni remotos y coloca un `.gitkeep` en cada directorio
obligatorio, porque Git no rastrea directorios vacíos; puedes quitarlo después de añadir contenido.

### Sin el asistente

Cada paso es un comando propio, que también funciona en scripts:

```sh
cerne init mi-proyecto --source ../mi-app     # o --clone <origen>, o ninguno para un proyecto nuevo
cd mi-proyecto
cerne workflow setup --provider speckit       # opcional; u openspec
cerne skill install claude                    # o codex, antigravity
cerne triage install claude                   # o codex
cerne runtime set implementer codex --workspace
cerne doctor
```

Consulta la [referencia de comandos](docs/es/commands.md) para los detalles de cada uno.

### Skills

Cerne instala sus skills en el workspace, por lo que no afectan a tus otros proyectos. Con `--global`,
valen para toda la máquina. Además del contexto del proyecto, `cerne-product-discovery` cuestiona una idea
inmadura antes de especificarla, y `cerne-git-workflow` inspecciona los repositorios y pide una confirmación
separada antes de que el agente ejecute cada branch, commit, push o Pull Request. Dos skills de terceros
vienen incluidas, en versiones fijadas: [`repo-polish`](https://github.com/WilliamSampaio/repo-polish) y
[`ponytail`](https://github.com/DietrichGebert/ponytail), que cambia cómo el agente escribe código. Consulta
[`cerne skill install`](docs/es/commands.md#cerne-skill-install-codexclaudeantigravity-cerne-contextcerne-product-discoverycerne-git-workflowrepo-polishponytail---global).

### Triaje y delegación

En Claude Code o Codex, Cerne puede clasificar lo que pides y entregar cada paso del trabajo al agente que
elegiste. `cerne setup` conecta el chat; `cerne runtime set` cambia quién cumple cada rol, y
`cerne triage status` muestra el resultado.

`cerne runtime models` pregunta a cada herramienta qué modelos ofrece (consulta [`cerne runtime`](docs/es/commands.md#cerne-runtime-listmodelssetunsetaddremoveblockunblock) para más detalles). Cuando el chat acaba de
encontrar una causa con evidencias y pides la corrección, va directo a la implementación si los archivos
no han cambiado. Al final de un flujo, informa los tokens usados en cada paso delegado (o dice que el uso
es desconocido). Si un agente alcanza su límite de uso, el chat lo informa y ofrece asumir los roles de
esa herramienta por el resto de la conversación, sin cambiar tu configuración. Para conversar en Codex,
usa `cerne triage install codex` y aprueba el hook con `/hooks`. Antigravity también puede cumplir
roles mediante `agy`. Instálalo e inicia sesión primero. Se comprobó con `agy` 1.5.31 real en Linux;
Windows y macOS siguen su documentación. Consulta [Tu primera solicitud](docs/es/getting-started.md#abre-tu-chat-y-haz-tu-primera-solicitud) para ver todos los pasos.

## ¿Por qué Cerne?

El nombre *Cerne* significa “núcleo”. El proyecto comienza con la administración local y segura del
workspace y fue diseñado para evolucionar hacia un harness independiente de modelos y proveedores,
capaz de coordinar agentes de IA en documentación, producto, implementación, validación y
mantenimiento.

Cerne sigue algunas reglas duraderas:

- tu conocimiento te pertenece y permanece accesible como archivos comunes e historial Git;
- el conocimiento privado y el código de la aplicación permanecen en repositorios separados, y un
  workspace puede asociar más de un repositorio de código;
- las integraciones se implementan mediante adaptadores, sin contaminar el dominio;
- el trabajo automatizado debe ser trazable y recibir solo el contexto necesario;
- push, merge, publicación, despliegue y operaciones destructivas requieren autorización explícita;
- los secretos y credenciales nunca deben almacenarse en los repositorios administrados.

Cerne mantiene tus archivos locales y no aloja, publica ni despliega nada. Solo inicia un agente de IA
mediante `cerne delegate`, para un rol que vinculaste a un agente instalado en tu máquina; la tarea y
los archivos que lee ese agente pueden enviarse a su proveedor. Solo las operaciones explícitas de
`init --clone`, `restore` y `skill install` hacen que el propio Cerne acceda a un origen remoto.

Un flujo muestra los pasos de una solicitud y quién cumple cada uno. Mientras no elijas un agente, el
propio chat hace el trabajo. El ejemplo muestra la salida en inglés:

```console
$ cerne --lang en pipeline show question
Flow: question (built-in)
Investigate how or why the project behaves.

1. analyze: analyst, reads only, this chat
   An answer with evidence, and whether this is a question, a defect, an improvement or an idea

May propose next: fix, improvement, idea
...
```

## Requisitos

- Linux, macOS o Windows;
- Git disponible en `PATH`;
- Go 1.26.5 o posterior en Windows, que aún no tiene un binario listo, o para compilar el proyecto.

Cerne está en 0.x: los comandos aún pueden cambiar entre versiones. El [changelog](CHANGELOG.md) enumera
todos los cambios.

El ejecutable `specify` de Spec Kit o `openspec` de OpenSpec es opcional y solo es necesario al
seleccionar ese workflow. Cerne nunca instala ni actualiza estas herramientas.
`cerne setup` muestra dónde obtenerlas.

## Instalación

En Linux y macOS, instala el binario standalone estable más reciente sin Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

Si `~/.local/bin` no está en tu `PATH`, añádelo antes de continuar; los próximos pasos llaman a `cerne`
directamente.

Inspecciona primero el instalador usando el mismo `curl` sin `| sh`. Para instalar una versión
fija, usa la URL de la release de esa tag:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/download/vX.Y.Z/install.sh |
  sh -s -- --version vX.Y.Z
```

El instalador escribe solo `~/.local/bin/cerne`, verifica checksums de la release antes de
reemplazar un archivo regular, rechaza destinos que sean directorios o symlinks, nunca usa `sudo` y
nunca edita perfiles del shell. Para eliminar Cerne por completo,
consulta [Desinstala](docs/es/getting-started.md#desinstala). Para instalación manual,
descarga el archivo compatible y `checksums.txt` desde la release, verifica el SHA-256, extrae
`cerne` y colócalo en `PATH`.

Instala directamente con Go:

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
cerne --help
```

Go coloca el binario en `GOBIN` o en `GOPATH/bin` cuando `GOBIN` no está definido. Asegúrate de que
ese directorio esté en `PATH`.

Para compilar una copia de desarrollo:

```sh
git clone https://github.com/WilliamSampaio/cerne.git
cd cerne
go build -o cerne ./cmd/cerne
./cerne --version
```

Para instalar el estado local del checkout para pruebas desde todo el host, sin depender de commits
ni del remoto:

```sh
go install ./cmd/cerne
# o
make install-local
```

En Windows, el binario generado es `cerne.exe`.

## Idioma

Los mensajes de la CLI están disponibles en inglés y portugués de Brasil. Guarda una preferencia o
sustitúyela para una sola ejecución:

```sh
cerne config set language en
cerne --lang pt-BR doctor
CERNE_LANG=en cerne status
```

La precedencia es `--lang`, `CERNE_LANG`, la preferencia guardada y, por último, `en`. Las salidas
estructuradas, comandos, flags, identificadores, códigos de salida y la versión son neutros respecto
al idioma.

## Manifiesto

El archivo `knowledge/cerne.json` identifica el proyecto y localiza sus repositorios de código:

```json
{
  "name": "mi-proyecto",
  "version": 2,
  "repositories": [
    { "name": "source", "path": "../source", "primary": true }
  ]
}
```

`"primary": true` marca el repositorio principal, siempre llamado `source`; los repositorios
adicionales son entradas de la misma lista. Cerne almacena una ruta relativa y normalizada siempre
que las plataformas y ubicaciones lo permitan. Los manifiestos sin `version`, o con la versión 1,
usan el formato anterior: ejecuta [`cerne migrate`](docs/es/commands.md#cerne-migrate) una vez para
convertirlos.

Una entrada también puede declarar un `origin`, guardado solo por un `cerne origin set <nombre>`
explícito, para que `cerne restore` obtenga los repositorios en otra máquina. Es visible para quien
tenga acceso al repositorio knowledge.

Con un workflow seleccionado, el manifiesto también contiene `"workflow":{"provider":"speckit"}`
o `"workflow":{"provider":"openspec"}`. El estado de instalación, la versión y la elección local de
agente no se guardan en el manifiesto.

## Referencia de comandos

Consulta la [referencia completa de comandos de Cerne](docs/es/commands.md).

## Códigos de salida y streams

| Código | Significado |
| --- | --- |
| `0` | Éxito, ayuda, workspace saludable, solo advertencias o estado pendiente consultado con éxito |
| `1` | Fallo operacional o error bloqueante encontrado por `doctor` |
| `2` | Uso inválido del comando o nombre de proyecto inválido |

La salida normal y la ayuda usan stdout. Los errores de uso y fallos operacionales usan stderr. Los
informes de `doctor`, incluidos los errores bloqueantes, usan stdout para mantener el diagnóstico en
un único stream.

En una terminal, todos los comandos usan los mismos símbolos: `✓` listo, `!` atención, `✗` error, `–` ausente
y `›` para el próximo paso. El color nunca es la única señal, y [`NO_COLOR`](https://no-color.org)
(cualquier valor no vacío) lo elimina. La salida redirigida (pipe, archivo, CI) no tiene acabado y mantiene
un formato estable, y `--json` nunca recibe acabado.

## Seguridad y privacidad

- Cerne mantiene tus archivos locales y nunca hace commit, push ni publicación de ellos.
- La tarea y los archivos que lee un agente pueden enviarse a su proveedor. `cerne runtime block` impide
  un agente en un workspace.
- Nunca guardes tokens, contraseñas ni claves privadas en ninguno de los repositorios.

Consulta [todas las reglas](docs/es/safety.md).

## Cómo contribuir

Las contribuciones son bienvenidas: consulta [CONTRIBUTING.md](CONTRIBUTING.md), en inglés. Para preguntas e
informes de errores, [abre una incidencia](https://github.com/WilliamSampaio/cerne/issues/new). El historial
de versiones está en [CHANGELOG.md](CHANGELOG.md).

## Roadmap y alcance

El alcance actual incluye configuración guiada, creación con source vacío, vinculado o clonado, bootstrap opcional de
workflow, validación, estado local, vínculo de source, descubrimiento de producto opcional para Codex y
Claude, y triaje opcional de las solicitudes hechas en Claude Code o Codex, con cada paso delegado en un
agente local. En el futuro, Cerne podrá ampliar la coordinación auditable de agentes para
documentación, implementación, validación y mantenimiento, sin depender de modelos, agentes o
proveedores específicos.

Cerne nunca hace commit ni push ni abre pull requests por sí mismo. La administración de alojamiento
remoto, el merge, la publicación, el despliegue y la interfaz gráfica tampoco forman parte de la CLI
actual.

## Licencia

Cerne se distribuye bajo la [Licencia MIT](LICENSE).
