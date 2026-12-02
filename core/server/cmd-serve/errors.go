package cmdserve

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/cyril-fl/tide/v2/core/domain"
)

// keptErrors is how many of its last failures serve publishes.
const keptErrors = 20

// recent are the last failures of this serve, for its status row: one serve per process.
var recent errorLog

type errorLog struct {
	mu    sync.Mutex
	items []domain.ServerError
}

// report logs a failure and keeps it for the status row.
func report(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	log.Print(text)
	recent.add(time.Now(), text)
}

func (l *errorLog) add(at time.Time, text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, domain.ServerError{At: at, Text: text})
	if len(l.items) > keptErrors {
		l.items = l.items[len(l.items)-keptErrors:]
	}
}

// list is a copy of the failures kept, never nil: the column is NOT NULL.
func (l *errorLog) list() []domain.ServerError {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]domain.ServerError{}, l.items...)
}
