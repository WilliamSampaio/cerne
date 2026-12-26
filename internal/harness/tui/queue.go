package tui

import "sync"

// queue hands values on in order without ever blocking the caller: the session log calls the screen under its lock,
// and a typed line must not wait for the command to finish a turn.
type queue[T any] struct {
	mu    sync.Mutex
	items []T
	wake  chan struct{}
}

func newQueue[T any]() *queue[T] { return &queue[T]{wake: make(chan struct{}, 1)} }

func (q *queue[T]) push(value T) {
	q.mu.Lock()
	q.items = append(q.items, value)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// run sends each value until stop closes or send reports false.
func (q *queue[T]) run(send func(T) bool, stop <-chan struct{}) {
	for {
		select {
		case <-q.wake:
		case <-stop:
			return
		}
		q.mu.Lock()
		items := q.items
		q.items = nil
		q.mu.Unlock()
		for _, item := range items {
			if !send(item) {
				return
			}
		}
	}
}
