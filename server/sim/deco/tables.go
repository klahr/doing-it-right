package deco

// Full ZHL-16C compartment data (16 compartments).
// Reference: Bühlmann, Albert A. "Tauchmedizin" (1995), Table 5.2.1a
// Each compartment has N2/He half-times and a/b M-value coefficients.

// Compartment holds the constants for one tissue compartment.
type Compartment struct {
	HalfTimeN2 float64 // minutes
	HalfTimeHe float64 // minutes
	AN2        float64 // M-value intercept
	BN2        float64 // M-value slope
	AHe        float64
	BHe        float64
}

// ZHL16C is the full 16-compartment Bühlmann ZHL-16C decompression model.
var ZHL16C = [16]Compartment{
	{HalfTimeN2: 4.0, HalfTimeHe: 1.51, AN2: 1.2599, BN2: 0.5050, AHe: 1.7474, BHe: 0.4245},
	{HalfTimeN2: 5.0, HalfTimeHe: 1.88, AN2: 1.1696, BN2: 0.5578, AHe: 1.6189, BHe: 0.4770},
	{HalfTimeN2: 8.0, HalfTimeHe: 3.02, AN2: 1.0000, BN2: 0.6514, AHe: 1.3830, BHe: 0.5747},
	{HalfTimeN2: 12.5, HalfTimeHe: 4.72, AN2: 0.8618, BN2: 0.7222, AHe: 1.1919, BHe: 0.6527},
	{HalfTimeN2: 18.5, HalfTimeHe: 6.99, AN2: 0.7562, BN2: 0.7825, AHe: 1.0458, BHe: 0.7223},
	{HalfTimeN2: 27.0, HalfTimeHe: 10.21, AN2: 0.6200, BN2: 0.8126, AHe: 0.9220, BHe: 0.7582},
	{HalfTimeN2: 38.3, HalfTimeHe: 14.48, AN2: 0.5043, BN2: 0.8434, AHe: 0.8205, BHe: 0.7957},
	{HalfTimeN2: 54.3, HalfTimeHe: 20.53, AN2: 0.4410, BN2: 0.8693, AHe: 0.7305, BHe: 0.8279},
	{HalfTimeN2: 77.0, HalfTimeHe: 29.11, AN2: 0.4000, BN2: 0.8910, AHe: 0.6502, BHe: 0.8553},
	{HalfTimeN2: 109.0, HalfTimeHe: 41.20, AN2: 0.3750, BN2: 0.9092, AHe: 0.5950, BHe: 0.8757},
	{HalfTimeN2: 146.0, HalfTimeHe: 55.19, AN2: 0.3500, BN2: 0.9222, AHe: 0.5545, BHe: 0.8903},
	{HalfTimeN2: 187.0, HalfTimeHe: 70.69, AN2: 0.3295, BN2: 0.9319, AHe: 0.5333, BHe: 0.8997},
	{HalfTimeN2: 239.0, HalfTimeHe: 90.34, AN2: 0.3065, BN2: 0.9403, AHe: 0.5189, BHe: 0.9073},
	{HalfTimeN2: 305.0, HalfTimeHe: 115.29, AN2: 0.2835, BN2: 0.9477, AHe: 0.5181, BHe: 0.9122},
	{HalfTimeN2: 390.0, HalfTimeHe: 147.42, AN2: 0.2610, BN2: 0.9544, AHe: 0.5176, BHe: 0.9171},
	{HalfTimeN2: 635.0, HalfTimeHe: 240.03, AN2: 0.2480, BN2: 0.9602, AHe: 0.5172, BHe: 0.9217},
}
