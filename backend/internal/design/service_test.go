package design

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeRepository struct {
	ownerID int64
	design  Design
	list    []Design
}

func (f fakeRepository) Create(context.Context, int64, DesignInput) (Design, error) {
	return f.design, nil
}

func (f fakeRepository) List(context.Context, int64, *uuid.UUID, int) ([]Design, error) {
	if f.list != nil {
		return f.list, nil
	}
	return []Design{f.design}, nil
}

func (f fakeRepository) Get(_ context.Context, ownerID int64, _ uuid.UUID) (Design, error) {
	if ownerID != f.ownerID {
		return Design{}, ErrDesignNotFound
	}
	return f.design, nil
}

func (f fakeRepository) Update(_ context.Context, ownerID int64, _ uuid.UUID, _ DesignInput) (Design, error) {
	if ownerID != f.ownerID {
		return Design{}, ErrDesignNotFound
	}
	return f.design, nil
}

func TestDesignItemLimits(t *testing.T) {
	service := NewService(fakeRepository{})
	base := DesignInput{
		BeadSizeMM: 8,
		WristCM:    16,
		Items: []DesignItem{
			{StoneID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc"), Position: 1, BeadCount: 10},
			{StoneID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd"), Position: 2, BeadCount: 10},
			{StoneID: uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abe"), Position: 3, BeadCount: 10},
		},
	}

	fourth := base
	fourth.Items = append(fourth.Items, DesignItem{
		StoneID:   uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf"),
		Position:  4,
		BeadCount: 10,
	})
	if _, err := service.Create(context.Background(), 7, fourth); !errors.Is(err, ErrInvalidDesign) {
		t.Fatalf("fourth item error = %v, want ErrInvalidDesign", err)
	}

	invalidBeadCount := base
	invalidBeadCount.Items[0].BeadCount = 61
	if _, err := service.Create(context.Background(), 7, invalidBeadCount); !errors.Is(err, ErrInvalidDesign) {
		t.Fatalf("invalid bead_count error = %v, want ErrInvalidDesign", err)
	}
}

func TestDesignOwnershipReadUpdate(t *testing.T) {
	ownerID := int64(7)
	otherUserID := int64(8)
	designID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	service := NewService(fakeRepository{
		ownerID: ownerID,
		design:  Design{PublicID: designID, OwnerID: ownerID, Status: "draft"},
	})

	if _, err := service.Get(context.Background(), otherUserID, designID); !errors.Is(err, ErrDesignNotFound) {
		t.Fatalf("cross-user read error = %v, want ErrDesignNotFound", err)
	}
	if _, err := service.Update(context.Background(), otherUserID, designID, DesignInput{
		BeadSizeMM: 8,
		WristCM:    16,
		Items:      []DesignItem{{StoneID: designID, Position: 1, BeadCount: 10}},
	}); !errors.Is(err, ErrDesignNotFound) {
		t.Fatalf("cross-user update error = %v, want ErrDesignNotFound", err)
	}
}

func TestDesignListNextCursor(t *testing.T) {
	designs := make([]Design, 50)
	for index := range designs {
		designs[index].PublicID = uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	}

	cursor := designListNextCursor(designs)
	if cursor == nil || *cursor != designs[len(designs)-1].PublicID.String() {
		t.Fatalf("next cursor = %v, want %s", cursor, designs[len(designs)-1].PublicID)
	}

	if cursor := designListNextCursor(designs[:49]); cursor != nil {
		t.Fatalf("short page cursor = %q, want nil", *cursor)
	}
}

type webReferenceRepository struct {
	fakeRepository
	stoneIDs map[string]uuid.UUID
}

func (r *webReferenceRepository) ResolveStoneReference(_ context.Context, reference string) (uuid.UUID, error) {
	stoneID, ok := r.stoneIDs[reference]
	if !ok {
		return uuid.Nil, ErrStoneUnavailable
	}
	return stoneID, nil
}

func TestNormalizeWebInputAcceptsShortStoneIDsAndZeroBasedPositions(t *testing.T) {
	stoneID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	service := NewService(&webReferenceRepository{stoneIDs: map[string]uuid.UUID{"aqua": stoneID}})

	normalized, err := service.NormalizeWebInput(context.Background(), WebDesignInput{
		BeadSizeMM: 8,
		WristCM:    16,
		Items: []WebDesignItem{
			{StoneID: "aqua", Position: 0},
		},
	})
	if err != nil {
		t.Fatalf("NormalizeWebInput() error = %v", err)
	}
	if normalized.Items[0].StoneID != stoneID {
		t.Fatalf("normalized stone ID = %s, want %s", normalized.Items[0].StoneID, stoneID)
	}
	if normalized.Items[0].Position != 1 {
		t.Fatalf("normalized position = %d, want 1", normalized.Items[0].Position)
	}
	if normalized.Items[0].BeadCount != 20 {
		t.Fatalf("normalized bead count = %d, want 20", normalized.Items[0].BeadCount)
	}
}

func TestNormalizeWebInputRejectsMixedBeadCounts(t *testing.T) {
	stoneOne := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	stoneTwo := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd")
	service := NewService(&webReferenceRepository{stoneIDs: map[string]uuid.UUID{"aqua": stoneOne, "clear": stoneTwo}})

	_, err := service.NormalizeWebInput(context.Background(), WebDesignInput{
		BeadSizeMM: 8,
		WristCM:    16,
		Items: []WebDesignItem{
			{StoneID: "aqua", Position: 0, BeadCount: 10},
			{StoneID: "clear", Position: 1},
		},
	})
	if !errors.Is(err, ErrInvalidDesign) {
		t.Fatalf("mixed bead counts error = %v, want ErrInvalidDesign", err)
	}
}

func TestNormalizeWebInputRejectsMixedPositionBases(t *testing.T) {
	stoneOne := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abc")
	stoneTwo := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abd")
	service := NewService(&webReferenceRepository{stoneIDs: map[string]uuid.UUID{"aqua": stoneOne, "clear": stoneTwo}})

	_, err := service.NormalizeWebInput(context.Background(), WebDesignInput{
		BeadSizeMM: 8,
		WristCM:    16,
		Items: []WebDesignItem{
			{StoneID: "aqua", Position: 0},
			{StoneID: "clear", Position: 3},
		},
	})
	if !errors.Is(err, ErrInvalidDesign) {
		t.Fatalf("mixed position bases error = %v, want ErrInvalidDesign", err)
	}
}
