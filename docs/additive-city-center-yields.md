# Additive city-center yields

New retail games pin `movement.city_center_yield_version` to `ctp2-additive-city-center-v1`. The center adds the terrain base, city, river (if present), and completed improvement yields. Worked tiles use the same calculation without the city bonus. Zero is a known yield, not a fallback. The original implementation already adds these components (`Cell.cpp:296–415`); replacing the base with the city yield was a Go server defect.

Production, city economy reports and production estimates share this yield calculation. For example, the unmodified center yields 15 shields on desert and 30 on mountain before river or improvement bonuses. Pyramids and Aristotle's Lyceum retain their different pinned costs (2160 and 3240); estimates for the current project account for accumulated work, whereas candidate prices are for the entire project.

Existing pins without the selector retain their previous behavior and bytes. The new selector neither migrates saved games nor activates native turn processing; native resource collection is separate.
