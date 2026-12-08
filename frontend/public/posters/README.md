# Movie posters

Put poster images here (portrait, about 2:3, e.g. 600×900 JPG). Each seeded
movie looks for `/posters/<slug>.jpg`:

| Movie | File name |
|---|---|
| Lokah Chapter 1: Chandra | `lokah-chapter-1-chandra.jpg` |
| Hail Mary | `hail-mary.jpg` |
| Thudarum | `thudarum.jpg` |
| L2: Empuraan | `l2-empuraan.jpg` |
| Bouma | `bouma.jpg` |
| Mayan | `mayan.jpg` |
| Hridayapoorvam | `hridayapoorvam.jpg` |
| Rekhachithram | `rekhachithram.jpg` |
| Officer on Duty | `officer-on-duty.jpg` |
| Alappuzha Gymkhana | `alappuzha-gymkhana.jpg` |

If a file is missing, the app draws a generated poster from the title, so
nothing breaks. For shows created in Admin you can also paste any image URL.

Rebuild the frontend after adding files: `docker compose up --build`.
