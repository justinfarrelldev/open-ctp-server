// Package actorbatch names the service-only capability at the engine boundary
// without exporting its constructor. Its zero value conveys no ownership.
package actorbatch

import "github.com/justinfarrelldev/open-ctp-server/internal/gameplay/service/internal/batchowner"

type Owner = batchowner.Owner

type Submission = batchowner.Submission
