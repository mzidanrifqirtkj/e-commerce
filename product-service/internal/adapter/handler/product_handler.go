package handler

import (
	"log"
	"net/http"

	"product-service/internal/adapter"
	"product-service/internal/adapter/handler/response"
	"product-service/internal/core/domain/entity"
	"product-service/internal/core/service"
	"product-service/utils/conv"

	"github.com/labstack/echo/v4"
)

// ProductHandlerInterface builds one handler per visibility rule. publishedOnly
// true is the public surface (only published rows); false is the admin surface
// (status taken from the query string for lists, unfiltered for detail).
type ProductHandlerInterface interface {
	GetAll(publishedOnly bool) echo.HandlerFunc
	GetByID(publishedOnly bool) echo.HandlerFunc
}

type productHandler struct {
	productService service.ProductServiceInterface
}

// GetAll implements [ProductHandlerInterface].
func (p *productHandler) GetAll(publishedOnly bool) echo.HandlerFunc {
	return func(c echo.Context) error {
		page := 1
		if parsed, err := conv.StringToInt64(c.QueryParam("page")); err == nil && parsed > 0 {
			page = int(parsed)
		}

		limit := 10
		if parsed, err := conv.StringToInt64(c.QueryParam("limit")); err == nil && parsed > 0 {
			limit = int(parsed)
		}

		query := entity.QueryStringProduct{
			Search:       c.QueryParam("search"),
			Page:         page,
			Limit:        limit,
			OrderBy:      c.QueryParam("order_by"),
			OrderType:    c.QueryParam("order_type"),
			CategorySlug: c.QueryParam("category_slug"),
		}

		// unparseable price is ignored; a negative price parses fine and the
		// repository rejects it with ErrInvalidRequest
		if parsed, err := conv.StringToInt64(c.QueryParam("start_price")); err == nil {
			query.StartPrice = parsed
		}
		if parsed, err := conv.StringToInt64(c.QueryParam("end_price")); err == nil {
			query.EndPrice = parsed
		}

		// public surface ignores any client status and forces published rows
		if publishedOnly {
			published := true
			query.Status = &published
		} else if s := c.QueryParam("status"); s != "" {
			if parsed, ok := conv.StatusToBool(s); ok {
				query.Status = &parsed
			}
		}

		products, countData, totalPage, err := p.productService.GetAll(c.Request().Context(), query)
		if err != nil {
			return respondError(c, "ProductHandler-1 GetAll", err)
		}

		respProducts := make([]response.ProductListResponse, len(products))
		for i, product := range products {
			respProducts[i] = toProductListResponse(product)
		}

		return c.JSON(http.StatusOK, response.DefaultResponseWithPagination{
			Message: "products retrieved successfully",
			Data:    respProducts,
			Pagination: &response.PaginationResponse{
				Page:       int64(page),
				PerPage:    int64(limit),
				TotalCount: countData,
				TotalPage:  totalPage,
			},
		})
	}
}

// GetByID implements [ProductHandlerInterface].
func (p *productHandler) GetByID(publishedOnly bool) echo.HandlerFunc {
	return func(c echo.Context) error {
		id, err := conv.StringToInt64(c.Param("id"))
		if err != nil || id <= 0 {
			log.Printf("[ProductHandler-2] GetByID: invalid id %q", c.Param("id"))
			return c.JSON(http.StatusBadRequest, response.DefaultResponse{Message: "invalid product id"})
		}

		// public detail returns only published rows; admin sees any status
		var status *bool
		if publishedOnly {
			published := true
			status = &published
		}

		product, err := p.productService.GetByID(c.Request().Context(), uint(id), status)
		if err != nil {
			return respondError(c, "ProductHandler-3 GetByID", err)
		}

		return c.JSON(http.StatusOK, response.DefaultResponse{
			Message: "product retrieved successfully",
			Data:    toProductDetailResponse(*product),
		})
	}
}

// toProductListResponse maps a list row.
func toProductListResponse(product entity.ProductEntity) response.ProductListResponse {
	return response.ProductListResponse{
		ID:            product.ID,
		ProductName:   product.Name,
		ParentID:      parentIDOf(product),
		ProductImage:  product.Image,
		CategoryName:  product.CategoryName,
		ProductStatus: product.Status,
		SalePrice:     product.SalePrice,
	}
}

// toProductDetailResponse maps a single product with its child variants.
func toProductDetailResponse(product entity.ProductEntity) response.ProductDetailResponse {
	child := make([]response.ProductChildResponse, len(product.Child))
	for i, c := range product.Child {
		child[i] = response.ProductChildResponse{
			ID:           c.ID,
			Weight:       c.Weight,
			Stock:        c.Stock,
			RegularPrice: c.RegularPrice,
			SalePrice:    c.SalePrice,
		}
	}

	return response.ProductDetailResponse{
		ID:            product.ID,
		ProductName:   product.Name,
		ParentID:      parentIDOf(product),
		ProductImage:  product.Image,
		CategoryName:  product.CategoryName,
		ProductStatus: product.Status,
		SalePrice:     product.SalePrice,
		RegularPrice:  product.RegularPrice,
		Unit:          product.Unit,
		Weight:        product.Weight,
		Stock:         product.Stock,
		Child:         child,
	}
}

// parentIDOf turns the nullable parent pointer into 0 for top-level products.
func parentIDOf(product entity.ProductEntity) int64 {
	if product.ParentID == nil {
		return 0
	}
	return *product.ParentID
}

// NewProductHandler registers the public /products routes and the admin
// /admin/products routes. Only the admin group runs the token middleware.
func NewProductHandler(
	e *echo.Echo,
	productService service.ProductServiceInterface,
	jwtService service.JWTServiceInterface,
) ProductHandlerInterface {
	h := &productHandler{productService: productService}

	e.GET("/products", h.GetAll(true))
	e.GET("/products/:id", h.GetByID(true))

	mid := adapter.NewMiddlewareAdapter(jwtService)
	adminGroup := e.Group("/admin/products")
	adminGroup.Use(mid.CheckToken())
	adminGroup.GET("", h.GetAll(false))
	adminGroup.GET("/:id", h.GetByID(false))

	return h
}
