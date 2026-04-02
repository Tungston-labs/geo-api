package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	_ "github.com/lib/pq"
)

var ctx = context.Background()

func round(val float64) float64 {
	return float64(int(val*10000)) / 10000
}

func main() {
	// DB connection
	db, err := sql.Open("postgres", "user=postgres password=password@123 dbname=geodb sslmode=disable")
	if err != nil {
		panic(err)
	}

	// Redis
	rdb := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
	})

	r := gin.Default()

	r.GET("/reverse", func(c *gin.Context) {
		latStr := c.Query("lat")
		lonStr := c.Query("lon")

		lat, _ := strconv.ParseFloat(latStr, 64)
		lon, _ := strconv.ParseFloat(lonStr, 64)

		// Round for caching
		latR := round(lat)
		lonR := round(lon)

		cacheKey := fmt.Sprintf("geo:%f:%f", latR, lonR)

		// 1. Check cache
		val, err := rdb.Get(ctx, cacheKey).Result()
		if err == nil {
			c.JSON(200, gin.H{
				"result": val,
				"source": "cache",
			})
			return
		}

		// 2. Query DB
		query := `
		SELECT name, place
		FROM places_india
		ORDER BY 
			CASE 
				WHEN place = 'suburb' THEN 1
    			WHEN place = 'neighbourhood' THEN 2
    			WHEN place = 'village' THEN 3
    			WHEN place = 'town' THEN 4
    			WHEN place = 'city' THEN 5
				ELSE 4
			END,
			way <-> ST_Transform(
				ST_SetSRID(ST_Point($1, $2), 4326),
				3857
			)
		LIMIT 1;
		`

		var name, place string

		err = db.QueryRow(query, lon, lat).Scan(&name, &place)
		if err != nil {
			fmt.Println("DB ERROR:", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": err.Error(),
			})
			return
		}

		result := fmt.Sprintf("%s (%s)", name, place)

		// 3. Cache result (24 hours)
		rdb.Set(ctx, cacheKey, result, 86400*1e9)

		c.JSON(200, gin.H{
			"result": result,
			"source": "db",
		})
	})

	r.Run(":8080")
}