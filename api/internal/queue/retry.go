package queue

import "time"

const (
	minRetry        = 3 * time.Second
	maxRetry        = 15 * time.Second
	openingSoon     = 30 * time.Second
	openingRetry    = 5 * time.Second
	checksUntilTurn = 4
)

func retryInQueue(position, rate int) time.Duration {
	wait := estimatedWait(position, rate) / checksUntilTurn
	return min(max(wait.Truncate(time.Second), minRetry), maxRetry)
}

func retryBeforeOpening(remaining time.Duration) time.Duration {
	if remaining <= openingSoon {
		return openingRetry
	}
	return maxRetry
}
