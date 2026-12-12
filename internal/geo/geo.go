package geo

import "math"

// earthRadiusKm must match EARTH_RADIUS_KM in site/lib.js: both sides decide
// which centres fall inside the radius.
const earthRadiusKm = 6371

// Distance returns the great-circle distance in kilometres (haversine).
func Distance(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	sinLat := math.Sin((lat2 - lat1) * rad / 2)
	sinLon := math.Sin((lon2 - lon1) * rad / 2)
	h := sinLat*sinLat + math.Cos(lat1*rad)*math.Cos(lat2*rad)*sinLon*sinLon
	return 2 * earthRadiusKm * math.Asin(math.Min(1, math.Sqrt(h)))
}
