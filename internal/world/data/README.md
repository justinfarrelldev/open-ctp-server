# Original CTP2 map presets

`retail-map.txt` is the unmodified original installation's `ctp2_data/default/gamedata/map.txt`, with line endings/trailing whitespace normalized. It preserves all four sizes and all eleven continent slider positions, including source field order. It is deliberately not replaced by a locally modified installation's map presets.

The server embeds it into the versioned v5 generator. Runtime asset/configuration changes cannot silently alter saved map lineage. `retail_plugins_test.go` compares parsed contents with the original installation when `CTPCLIENT` is present. The original scalar implementation is in `ctp2/ctp2_source_code/ctp2_code/mapgen/`; `retail_plugins_test.go` checks independent compiled-C++ golden outputs and RNG draw counts, without external test-script dependencies.

The dimensions in this preset lookup table (small: 24×48) are NOT the generated small dimensions: `ConstDB::GetMapSizeMapPoint` reads 26×52 from original `Const.txt`, and `MapDatabase::FindBestMapSizeMatch` chooses this nearest-area preset. The server preserves that distinction.
