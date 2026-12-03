//go:build !noembed

package sidecar

import _ "embed"

// O node.exe não é mais embutido: o sidecar roda no Node.js do sistema.
//
//go:embed assets/dsh-runtime.zip
var runtimeZip []byte
