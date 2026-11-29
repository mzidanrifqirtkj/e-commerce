package handler

import (
	"log"
	"net/http"

	"product-service/internal/adapter"
	"product-service/internal/adapter/handler/request"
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
	Create(c echo.Context) error
	Update(c echo.Context) error
	Delete(c echo.Context) error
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
			return respondError(c, err)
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
			return respondError(c, err)
		}

		return c.JSON(http.StatusOK, response.DefaultResponse{
			Message: "product retrieved successfully",
			Data:    toProductDetailResponse(*product),
		})
	}
}

// Create implements [ProductHandlerInterface]. Admin only: the route sits behind
// the token middleware.
func (p *productHandler) Create(c echo.Context) error {
	req := request.ProductRequest{}
	if err := c.Bind(&req); err != nil {
		log.Printf("[ProductHandler-4] Create: %v", err)
		return c.JSON(http.StatusBadRequest, response.DefaultResponse{Message: err.Error()})
	}

	if err := c.Validate(&req); err != nil {
		log.Printf("[ProductHandler-5] Create: %v", err)
		return c.JSON(http.StatusUnprocessableEntity, response.DefaultResponse{Message: err.Error()})
	}

	// an omitted status stays unpublished so a new product is never public by accident
	status := "unpublished"
	if req.Status != nil {
		status = *req.Status
	}

	if err := p.productService.Create(c.Request().Context(), requestToProductEntity(req, status)); err != nil {
		return respondError(c, err)
	}

	return c.JSON(http.StatusCreated, response.DefaultResponse{Message: "product created successfully"})
}

// Update implements [ProductHandlerInterface]. Admin only: the route sits behind
// the token middleware.
func (p *productHandler) Update(c echo.Context) error {
	id, err := conv.StringToInt64(c.Param("id"))
	if err != nil || id <= 0 {
		log.Printf("[ProductHandler-7] Update: invalid id %q", c.Param("id"))
		return c.JSON(http.StatusBadRequest, response.DefaultResponse{Message: "invalid product id"})
	}

	req := request.ProductRequest{}
	if err := c.Bind(&req); err != nil {
		log.Printf("[ProductHandler-8] Update: %v", err)
		return c.JSON(http.StatusBadRequest, response.DefaultResponse{Message: err.Error()})
	}

	if err := c.Validate(&req); err != nil {
		log.Printf("[ProductHandler-9] Update: %v", err)
		return c.JSON(http.StatusUnprocessableEntity, response.DefaultResponse{Message: err.Error()})
	}

	// the repository writes every column, so an omitted status would silently
	// become an empty string; require it instead of guessing
	if req.Status == nil {
		log.Printf("[ProductHandler-10] Update: status is required")
		return c.JSON(http.StatusUnprocessableEntity, response.DefaultResponse{Message: "status is required"})
	}

	// a child ID must already belong to this product; otherwise the repository
	// re-parents another product's variant onto this one
	if req.Details != nil {
		existing, err := p.productService.GetByID(c.Request().Context(), uint(id), nil)
		if err != nil {
			return respondError(c, err)
		}

		owned := make(map[int64]bool, len(existing.Child))
		for _, child := range existing.Child {
			owned[child.ID] = true
		}

		for _, d := range req.Details {
			if d.ID != nil && !owned[*d.ID] {
				log.Printf("[ProductHandler-13] Update: variant %d not in product %d", *d.ID, id)
				return c.JSON(http.StatusUnprocessableEntity, response.DefaultResponse{Message: "variant does not belong to this product"})
			}
		}
	}

	reqEntity := requestToProductEntity(req, *req.Status)

	// the repository treats nil children as "not sent" and an empty slice as
	// "delete all variants", so an omitted details list must stay nil
	if req.Details == nil {
		reqEntity.Child = nil
	}

	// an existing variant keeps its ID so the repository updates it in place;
	// a variant without ID is inserted as new
	for i, d := range req.Details {
		if d.ID != nil {
			reqEntity.Child[i].ID = *d.ID
		}
	}

	if err := p.productService.Update(c.Request().Context(), uint(id), reqEntity); err != nil {
		return respondError(c, err)
	}

	return c.JSON(http.StatusOK, response.DefaultResponse{Message: "product updated successfully"})
}

// Delete implements [ProductHandlerInterface]. Admin only: the route sits behind
// the token middleware. The repository refuses a product that still has variants.
func (p *productHandler) Delete(c echo.Context) error {
	id, err := conv.StringToInt64(c.Param("id"))
	if err != nil || id <= 0 {
		log.Printf("[ProductHandler-14] Delete: invalid id %q", c.Param("id"))
		return c.JSON(http.StatusBadRequest, response.DefaultResponse{Message: "invalid product id"})
	}

	if err := p.productService.Delete(c.Request().Context(), uint(id)); err != nil {
		return respondError(c, err)
	}

	return c.JSON(http.StatusOK, response.DefaultResponse{Message: "product deleted successfully"})
}

// requestToProductEntity maps the write payload to the entity. Each variant
// inherits the parent's category and status, because the FK and the public
// filter read those columns on the child row.
func requestToProductEntity(req request.ProductRequest, status string) entity.ProductEntity {
	children := make([]entity.ProductEntity, len(req.Details))
	for i, d := range req.Details {
		children[i] = entity.ProductEntity{
			CategorySlug: req.CategorySlug,
			Status:       status,
			Image:        d.Image,
			Weight:       d.Weight,
			Stock:        d.Stock,
			RegularPrice: d.RegularPrice,
			SalePrice:    d.SalePrice,
		}
	}

	return entity.ProductEntity{
		CategorySlug: req.CategorySlug,
		Name:         req.Name,
		Unit:         req.Unit,
		Variant:      req.Variant,
		Description:  req.Description,
		Status:       status,
		Child:        children,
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
	adminGroup.Use(mid.CheckToken(), adapter.RequireRole(adapter.RoleSuperAdmin))
	adminGroup.GET("", h.GetAll(false))
	adminGroup.GET("/:id", h.GetByID(false))
	adminGroup.POST("", h.Create)
	adminGroup.PUT("/:id", h.Update)
	adminGroup.DELETE("/:id", h.Delete)

	return h
}
