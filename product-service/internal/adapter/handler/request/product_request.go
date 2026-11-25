package request

// ProductRequest is the payload for creating or updating a product.
//
// Status is a pointer so "not sent" stays distinguishable from "explicitly
// unpublished", same as CategoryRequest. Details holds the variants; on update
// the list is a full replacement.
type ProductRequest struct {
	Name         string                 `json:"name" validate:"required"`
	CategorySlug string                 `json:"category_slug" validate:"required"`
	Unit         string                 `json:"unit"`
	Variant      int                    `json:"variant"`
	Description  string                 `json:"description"`
	Status       *string                `json:"status" validate:"omitempty,oneof=published unpublished"`
	Details      []ProductDetailRequest `json:"details"`
}

// ProductDetailRequest is one variant of a product.
//
// ID is only needed on update: it tells the repository which existing variant
// to keep instead of inserting a new row.
type ProductDetailRequest struct {
	ID           *int64  `json:"id"`
	Stock        int     `json:"stock"`
	Image        string  `json:"image"`
	Weight       int     `json:"weight"`
	SalePrice    float64 `json:"sale_price"`
	RegularPrice float64 `json:"regular_price"`
}
