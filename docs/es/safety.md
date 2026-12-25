# Seguridad y privacidad

- `cerne agent` envía los prompts y el contenido de los archivos que lee al modelo conectado. En la terminal,
  pide aprobación antes de editar o ejecutar shell; `--prompt` rechaza esas herramientas sin
  `--allow edit,shell`. `--allow shell` autoriza ampliamente comandos que empiezan en la carpeta de trabajo,
  pero pueden acceder a otras rutas permitidas al usuario.
  Las credenciales y sesiones se guardan en archivos privados en `~/.cerne/agent`, fuera de los repositorios.
  El uso elegible del plan ChatGPT Plus comparte el límite con otras aplicaciones; consulta
  https://chatgpt.com/settings/usage.

[English](../en/safety.md) · [Português (Brasil)](../pt-BR/safety.md) · **Español**

- `doctor` y `status` son de solo lectura.
- `link` actualiza únicamente `knowledge/cerne.json` después de completar todas las validaciones.
- El setup del workflow usa argumentos fijos, sin shell, recibe un entorno reducido y un HOME/perfil
  temporal del provider, y desactiva la telemetría de OpenSpec. No recibe rutas de repositorios de código y no registra la
  salida bruta del provider. El provider sigue siendo un ejecutable local: usa solo instalaciones de
  confianza.
- El clon usa argumentos Git fijos sin shell, una lista de protocolos permitidos, staging privado y
  promoción sin reemplazo. El origen y la salida Git bruta no aparecen en la salida de Cerne ni en
  la auditoría, y clonar nunca guarda el origen en el manifiesto; la autenticación sigue siendo externa y Git conserva el origen como
  remoto `origin`.
- `restore` mantiene su auditoría privada en `~/.cerne/audit`, valida ambos límites Git y usa
  rollback por identidad con promoción sin reemplazo. Los orígenes declarados en el manifiesto se
  muestran y solo se usan tras confirmación o con `--use-declared-origins`.
- `link`, `init --source` e `init --clone` guardan el remoto `origin` en el manifiesto solo cuando es
  una única URL `https` o `ssh` sin credenciales, query ni fragmento, y nunca muestran la URL.
- `skill install` escribe solo en el workspace más cercano o, con `--global`, en el perfil del agente. Valida el paquete oficial
  incorporado antes de copiar y rechaza contenido desconocido en el destino. Las skills de terceros
  (`repo-polish` y `ponytail`) se descargan sin credenciales y solo se instalan si coinciden con el
  contenido fijado.
- `triage` y `delegate` guardan tus elecciones solo en tu máquina, en `~/.cerne`, nunca en los
  repositorios administrados. La tarea y los archivos que lee un agente pueden enviarse a su proveedor;
  `cerne runtime block` impide un agente en un workspace.
- Después de cada paso delegado, Cerne compara knowledge y todos los repositorios registrados con su
  estado anterior e informa lo que está prohibido, sin revertirlo. No detecta cambios en archivos
  ignorados por Git ni fuera de esos repositorios. La auditoría en `~/.cerne/audit` nunca contiene la
  tarea ni la respuesta, y ningún agente se inicia sin ella.
- Un intento fallido conserva el workspace base y la auditoría, y solo elimina una nueva raíz
  perteneciente al provider.
- La inspección Git desactiva locks opcionales y prompts y elimina variables `GIT_*` capaces de
  redirigir los procesos hijos.
- Solo `init --clone`, `restore` o `skill install` explícito puede acceder a un origen; solo los dos
  primeros pueden usar credenciales externas.
- No guardes tokens, contraseñas, claves privadas u otros secretos en los repositorios administrados.
