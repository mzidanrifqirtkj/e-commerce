package response

import "time"

// ProductListResponse is a row of the product list.
type ProductListResponse struct {
	ID            int64     `json:"id"`
	ProductName   string    `json:"product_name"`
	ParentID      int64     `json:"parent_id"`
	ProductImage  string    `json:"product_image"`
	CategoryName  string    `json:"category_name"`
	ProductStatus string    `json:"product_status"`
	SalePrice     float64   `json:"sale_price"`
	CreatedAt     time.Time `json:"created_at"`
}

// ProductDetailResponse is a single product with its child variants.
type ProductDetailResponse struct {
	ID            int64                  `json:"id"`
	ProductName   string                 `json:"product_name"`
	ParentID      int64                  `json:"parent_id"`
	ProductImage  string                 `json:"product_image"`
	CategoryName  string                 `json:"category_name"`
	ProductStatus string                 `json:"product_status"`
	SalePrice     float64                `json:"sale_price"`
	RegularPrice  float64                `json:"regular_price"`
	CreatedAt     time.Time              `json:"created_at"`
	Unit          string                 `json:"unit"`
	Weight        int                    `json:"weight"`
	Stock         int                    `json:"stock"`
	Child         []ProductChildResponse `json:"child"`
}

// ProductChildResponse is one variant inside ProductDetailResponse.
type ProductChildResponse struct {
	ID           int64   `json:"id"`
	Weight       int     `json:"weight"`
	Stock        int     `json:"stock"`
	RegularPrice float64 `json:"regular_price"`
	SalePrice    float64 `json:"sale_price"`
}
