# asset-types v1 (rendering)

Danh mục loại tài sản của bước 11 (Storyboard): nhóm, loại, loại bộ vẽ (`kind`) và yêu cầu mặc định của từng loại. Danh mục nằm trong code, không có bảng DB. Mã: `services/rendering/domain/asset_types.py` (`catalog_json`), route ở `services/rendering/adapters/http/check_server.py`. Thiết kế của tài sản: [`storyboard-v1.md`](storyboard-v1.md) (mục Tài sản).

## HTTP

| Phương thức | Đường dẫn | Bên gọi | Trả về |
|---|---|---|---|
| GET | `/v1/asset-types` | visual-service (`RENDERING_URL`, mạng `backend`) | `200` danh mục (dưới). Không có tham số, không có thân; không đọc DB nên không có lỗi `500` từ DB |

api-gateway chuyển tiếp nguyên văn route này (`GET /v1/asset-types`, `services/api-gateway/src/routes/assetTypes.js`, timeout 5 giây) để web-gui dựng ô chọn nhóm và loại của tài sản. visual-service cũng đọc danh mục để kiểm `type` và `kind` của từng tài sản (`AssetSpecProblems`, cảnh báo `m-asset-spec`).

visual-service coi danh mục rỗng (không có nhóm hoặc không có loại) là lỗi, không dùng danh mục rỗng làm mặc định: khi đó mọi loại sẽ bị từ chối.

## Hình dạng

```json
{
  "groups": [ { "group_id": "character", "label": "Nhân vật" } ],
  "types": [
    { "type_id": "human", "group_id": "character", "kind": "character", "label": "Người",
      "needs_articulation": true, "needs_states": true,
      "layer_hints": "xương (đầu, thân, tay, chân), biểu cảm, góc nhìn" }
  ]
}
```

- `groups`: theo thứ tự hiển thị. Mã nhóm hiện có: `character`, `prop`, `setting`, `nature_science`, `concept`, `infographic`, `interface`, `guidance`, `effect`.
- `types`: mỗi loại thuộc đúng một nhóm (`group_id`). `kind` ∈ `character`, `prop`, `graphic`, `backdrop`, đúng từ vựng của `kind` tài sản. Khi tài sản có `type`, rendering lấy `kind` và `group` của tài sản từ loại này (`_resolve_type`); `group` gửi lên mà lệch loại thì bị từ chối.
- `needs_articulation` (bool): loại này phải khai `articulation` trước khi vẽ. Rendering trả `409` mã `asset_no_articulation` nếu thiếu (xem [`storyboard-v1.md`](storyboard-v1.md), mục Route).
- `needs_states` (bool): loại này nên khai `states`. Chỉ là gợi ý cho AI và Creator, không chặn vẽ.
- `layer_hints` (chuỗi): gợi ý ngắn về các lớp hay điểm neo cần tách khi vẽ; đưa nguyên vào prompt vẽ.

Số loại và nội dung cụ thể theo `_ROWS` trong `asset_types.py`; file đó là nguồn duy nhất, tài liệu này không liệt kê lại từng dòng.

## Lỗi

| Mã | Khi nào | Thân |
|---|---|---|
| `200` | luôn, khi chạy được | danh mục |

Không có lỗi nghiệp vụ: danh mục là hằng số trong code, mọi thay đổi là thay đổi code và cần rebuild `rendering`.

## Luật

- Mã `type_id` và `group_id` là snake_case ascii, không đổi sau khi phát hành: tài sản đã lưu `type` theo mã này.
- Thêm loại: thêm dòng vào `_ROWS` và, nếu là nhóm mới, vào `GROUPS`; không cần đổi migration. Đổi `needs_articulation` của loại đã có không tự sửa tài sản cũ; tài sản cũ bị kiểm lại khi vẽ.
