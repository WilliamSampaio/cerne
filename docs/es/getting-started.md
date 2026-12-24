# Primeros pasos con Cerne

[English](../en/getting-started.md) · [Português (Brasil)](../pt-BR/getting-started.md) ·
**Español**

Para Cerne v0.23.0 (manifiesto v3). [Sugiere una corrección](https://github.com/WilliamSampaio/cerne/issues/new).

Cerne mantiene las especificaciones, decisiones e instrucciones de IA de un proyecto en un
repositorio Git `knowledge`, separado de sus repositorios de código, para que personas y
agentes trabajen con el mismo contexto sin mezclar ambos. La raíz del workspace conecta estos
repositorios y no es un repositorio Git. Cerne nunca hace commit, push, publicación ni despliegue de
tu trabajo.

## Instala

Necesitas Git en `PATH` y Linux, macOS o Windows (con Go en Windows).

En Linux y macOS, instala el binario standalone más reciente sin Go:

```sh
curl --proto '=https' --tlsv1.2 -fsSL \
  https://github.com/WilliamSampaio/cerne/releases/latest/download/install.sh | sh
~/.local/bin/cerne --version
```

El instalador escribe solo `~/.local/bin/cerne`, nunca usa `sudo` y nunca edita archivos de perfil
del shell. Si `~/.local/bin` no está en `PATH`, añádelo manualmente. Para versiones fijas o
instalación manual, consulta [Instalación](../../README.es.md#instalación). Para eliminar Cerne,
consulta [Desinstala](#desinstala).

Para instalar con Go (necesario en Windows):

```sh
go install github.com/WilliamSampaio/cerne-cli/cmd/cerne@latest
cerne --version
```

Go instala el binario en `GOBIN` o en `GOPATH/bin`. Añade ese directorio a `PATH` si no se encuentra
`cerne`. Los mensajes de la CLI están en inglés por defecto; consulta
[Idioma](../../README.es.md#idioma) para cambiar a portugués de Brasil.

## Configura con `cerne setup`

Ejecuta `cerne setup` dentro del repositorio Git de tu proyecto (o en cualquier carpeta para un
proyecto nuevo):

```sh
cd mi-app
cerne setup
```

El asistente comprueba qué está instalado y hace como máximo cinco preguntas, cada una con una
sugerencia aceptada con Enter:

1. **Dónde está el código** — repositorio actual, otra ruta, clonar un origen o proyecto nuevo.
2. **Dónde crear el workspace** — sugerido junto al repositorio (`../mi-app-workspace`).
3. **En qué chat conversas** — Claude Code o Codex.
4. **Quién escribe el código** — este chat u otro agente instalado.
5. **Qué workflow de especificación usar** — `Ahora no`, Spec Kit u OpenSpec.

Nada cambia antes de confirmar el resumen. Rechazar, pulsar Esc o Ctrl-C, o cerrar la entrada deja
todos los archivos intactos.

> **Privacidad:** Cuando un agente trabaja en un paso, la tarea y los archivos que lee pueden enviarse
> a su proveedor. Cerne nunca hace commit ni push; revisar y hacer commit te corresponde a ti.

## Abre tu chat y haz tu primera solicitud

Cuando `cerne setup` termina, muestra el comando para abrir tu chat en la raíz del workspace, por
ejemplo:

```sh
cd ../mi-app-workspace && claude
```

Abre siempre el chat en la raíz del workspace para que cargue las skills del workspace y el triaje.

- **Solo en Codex:** abre Codex, ejecuta `/hooks` y aprueba el hook de Cerne antes de enviar un
  mensaje. Hasta entonces, Codex lo ignora.

Pide un cambio con palabras sencillas, por ejemplo: *"El descuento se aplica dos veces. Corrígelo."*
El chat elige un flujo, ejecuta los pasos de solo lectura sin preguntar y pide tu aprobación antes de
delegar un paso que escribe.

Para desactivar el triaje en este workspace o quitarlo del chat:

```sh
cerne triage off
cerne triage uninstall claude
```

## Entiende la estructura

```text
mi-app-workspace/
├── knowledge/
│   ├── .git/
│   ├── cerne.json
│   ├── README.md
│   ├── product/
│   ├── specs/
│   ├── decisions/
│   ├── policies/
│   └── runs/
└── mi-app/
    └── .git/
```

`mi-app/` aparece con `--clone`, con el nombre tomado del origen. Con `--source`, que el asistente usa
para tu repositorio actual, el código queda donde está; sin ninguna de las opciones, solo existe `knowledge`.

Empieza por `knowledge/README.md`; usa tu idioma efectivo (`en` o `pt-BR`) y explica las colecciones
y los límites. Trabaja con `knowledge` y cada repositorio de código como repositorios Git separados: cada uno tiene su
propio historial, ramas y remotos. Nunca guardes credenciales ni secretos en ninguno de ellos.

## Completa o actualiza un workspace existente

Ejecuta `cerne setup` dentro de un workspace existente para ver qué está listo y actuar solo en lo
que falta o está desactualizado:

- registrar orígenes que faltan en el manifiesto o cambiaron (`cerne link`);
- actualizar skills de Cerne desactualizadas en los chats conectados;
- reinstalar hooks de triaje cambiados;
- preparar un workflow declarado o adoptar Spec Kit u OpenSpec cuando no hay ninguno declarado.

Si todo está listo, `cerne setup` no cambia nada.

## Paso a paso sin el asistente

Para scripts o automatización, cada paso tiene un comando propio:

```sh
cerne init mi-proyecto --source ../mi-app
cd mi-proyecto
cerne workflow setup --provider speckit --runtime claude
cerne skill install claude
cerne triage install claude
cerne runtime set implementer codex --workspace
```

Usa `cerne init mi-proyecto` para un proyecto vacío, `--source <carpeta>` para vincular código
existente o `--clone <origen>` para clonar un repositorio remoto. Comprueba el workspace en cualquier momento con `cerne`, `cerne status` o `cerne doctor`.

## Restaura un espacio de trabajo existente

`cerne link`, `cerne init --source` y `cerne init --clone` registran el origen de cada repositorio en el
manifiesto, así que basta con el origen de `knowledge`. Cerne muestra lo que va a clonar y pide
confirmación:

```sh
cerne restore git@host:org/knowledge.git
```

Los repositorios sin origen, o fuera de la raíz del workspace, aparecen al final con el comando
`cerne link` que los registra de nuevo.

Cerne crea un destino nuevo y se niega a reemplazar uno existente.

## Desinstala

```sh
cerne uninstall --dry-run
cerne uninstall
```

El primer comando solo muestra lo que se eliminaría y conservaría. El segundo muestra la misma lista y
pregunta antes de cambiar nada. Después, Cerne elimina, en este orden:

1. su hook y sus permisos en Claude Code y Codex;
2. las skills que instaló para todos los proyectos;
3. su configuración e historial en `~/.cerne`;
4. el propio programa. En Windows, o si otra herramienta lo instaló, Cerne muestra el archivo para que
   lo borres.

Tus proyectos nunca cambian: `knowledge`, el código y las skills del workspace quedan donde están. Las
skills que cambiaste se conservan, y Cerne pregunta antes de borrar tus propios flujos y roles. En
scripts, usa `--yes`, que también los conserva.

Si un paso falla, el programa permanece, para que resuelvas la causa y ejecutes el comando otra vez.

Cerne te deja esto a ti:

- **El autocompletado** que añadiste a `~/.bashrc` o `~/.zshrc`.
- **Las skills del workspace**, en `.claude/skills` y `.agents/skills`. Puedes borrar las carpetas que
  contienen `.cerne-install.json`.
- **El registro de Codex** de tu aprobación del hook, en `config.toml`, en `[hooks.state]`.

**¿Borraste el programa a mano?** Los chats siguen llamando a un hook que ya no existe. Reinstala Cerne y
ejecuta `cerne uninstall`.

## Detalles de los comandos

Consulta la [referencia de comandos](commands.md), los
[códigos de salida](../../README.es.md#códigos-de-salida-y-streams) y las reglas de
[seguridad y privacidad](safety.md). Para obtener instrucciones de
recuperación, consulta la [solución de problemas](troubleshooting.md).
