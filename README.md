# File Scanner

## Mô tả

Ứng dụng viết bằng Go Fyne, dùng để tìm kiếm các file có chứa pattern hex nào đó trong một folder bất kì
```
./
├── src/
│   ├── go.mod
│   ├── go.sum
│   ├── main.go
│   ├── scanner.exe
│   ├── scanner.go
│   └── utils.go
└── README.md
```

## Flow của chương trình

Người dùng chọn directory để quét -> Chương trình sử dụng nhiều go routines để quét tất cả các file, nếu file lớn thì chia ra từng chunk nhỏ để đọc, tránh sử dụng quá nhiều memory -> Cập nhật giao diện song song với quá trình quét

## Tại sao sử dụng đa luồng?

Nếu folder lớn, vài tới vài chục GB thì quét sẽ rất lâu, thậm chí mất vài giờ. Vì vậy sử dụng đa luồng để tối ưu tốc độ, cho phép quét nhiều file cùng một lúc, đồng thời giúp việc quét và cập nhật giao diện có thể diễn ra song song.

Các kỹ thuật chính sử dụng
- Worker pool: Để kiểm soát số lượng thread, không tạo ra quá nhiều thread gây tốn bộ nhớ
- Mutex: Tránh việc các thread chỉnh sửa tài nguyên cùng lúc, gây ra race condition
- Wait Group: Đợi tất cả các go routines xong việc
- File chunk reading: Đọc file theo từng chunk, tối ưu bộ nhớ
- Update giao diện theo từng khoảng thời gian, tránh việc update liên tục gây lag

## Điểm cộng và trừ của lập trình đa luồng

### Điểm cộng
- Tối ưu hiệu suất
- Tăng responsiveness, vì giao diện không cần đợi tác vụ nền để update
- Hiệu quả trong xử lý bất đồng bộ (ví dụ như đọc file, gửi web request). Trong khi chờ dữ liệu gửi về, CPU có thể làm việc khác

### Điểm trừ
- Độ phức tạp cao: Phải biết kiểm soát thứ tự các luồng
- Race condition: Khi hai hoặc nhiều luồng cùng thay đổi một tài nguyên khiến cho kết quả có thể bị sai lệch một cách ngẫu nhiên
- Deadlock: Khi luồng A đợi luồng B, luồng B lại đợi luồng A -> hệ thống dừng
- Nếu tạo quá nhiều luồng có giảm hiệu suất vì CPU phải quản lý quá nhiều luồng và bộ nhớ sử dụng cũng tăng
- Khó debug hơn lập trình tuần tự

Tuy nhiên nếu giải quyết được các vấn đề này thì lập trình đa luồng là một công cụ vô cùng mạnh mẽ.