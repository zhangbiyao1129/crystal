package order

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeInventoryRepository struct {
	mu            sync.Mutex
	onHand        map[int64]int
	reserved      map[int64]int
	reservations  []Reservation
	reserveCalled int
}

func (f *fakeInventoryRepository) Reserve(_ context.Context, orderID int64, lines []ReservationLine, expiresAt time.Time) ([]Reservation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.reserveCalled++
	for _, line := range lines {
		if f.onHand[line.StoneID]-f.reserved[line.StoneID] < line.Quantity {
			return nil, ErrInventoryUnavailable
		}
	}
	reservations := make([]Reservation, 0, len(lines))
	for _, line := range lines {
		f.reserved[line.StoneID] += line.Quantity
		reservation := Reservation{
			OrderID:   orderID,
			StoneID:   line.StoneID,
			Quantity:  line.Quantity,
			Status:    ReservationActive,
			ExpiresAt: expiresAt,
		}
		f.reservations = append(f.reservations, reservation)
		reservations = append(reservations, reservation)
	}
	return reservations, nil
}

func (f *fakeInventoryRepository) reservedFor(stoneID int64) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reserved[stoneID]
}

func TestLastUnitReservationRace(t *testing.T) {
	repository := &fakeInventoryRepository{
		onHand:   map[int64]int{101: 1},
		reserved: map[int64]int{},
	}
	service := NewReservationService(repository)
	start := make(chan struct{})
	results := make(chan error, 2)
	var waitGroup sync.WaitGroup

	for orderID := int64(1); orderID <= 2; orderID++ {
		waitGroup.Add(1)
		go func(orderID int64) {
			defer waitGroup.Done()
			<-start
			_, err := service.Reserve(context.Background(), orderID, []ReservationLine{{
				StoneID:  101,
				Quantity: 1,
				Mode:     InventoryFinite,
			}}, time.Now().Add(30*time.Minute))
			results <- err
		}(orderID)
	}

	close(start)
	waitGroup.Wait()
	close(results)

	var successful, unavailable int
	for err := range results {
		switch {
		case err == nil:
			successful++
		case errors.Is(err, ErrInventoryUnavailable):
			unavailable++
		default:
			t.Fatalf("reserve error = %v", err)
		}
	}
	if successful != 1 || unavailable != 1 {
		t.Fatalf("successful=%d unavailable=%d, want one of each", successful, unavailable)
	}
	if got := repository.reservedFor(101); got != 1 {
		t.Fatalf("reserved inventory = %d, want 1", got)
	}
}

func TestUnlimitedInventoryDoesNotReserve(t *testing.T) {
	repository := &fakeInventoryRepository{
		onHand:   map[int64]int{},
		reserved: map[int64]int{},
	}
	service := NewReservationService(repository)

	reservations, err := service.Reserve(context.Background(), 99, []ReservationLine{{
		StoneID:  202,
		Quantity: 1,
		Mode:     InventoryUnlimited,
	}}, time.Now().Add(30*time.Minute))
	if err != nil {
		t.Fatalf("reserve unlimited inventory: %v", err)
	}
	if len(reservations) != 0 {
		t.Fatalf("reservations = %+v, want none", reservations)
	}
	if repository.reserveCalled != 0 {
		t.Fatalf("repository reserve calls = %d, want 0", repository.reserveCalled)
	}
}
