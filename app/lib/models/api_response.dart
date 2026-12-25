/// Generic API response wrapper
class ApiResponse<T> {
  final T? data;
  final String? error;
  final int statusCode;
  final bool isSuccess;
  final Map<String, String> headers;

  ApiResponse({
    this.data,
    this.error,
    required this.statusCode,
    required this.isSuccess,
    this.headers = const {},
  });

  factory ApiResponse.success(
    T data,
    int statusCode, {
    Map<String, String> headers = const {},
  }) {
    return ApiResponse(
      data: data,
      statusCode: statusCode,
      isSuccess: true,
      headers: headers,
    );
  }

  factory ApiResponse.error(String error, int statusCode, {T? data}) {
    return ApiResponse(
      data: data,
      error: error,
      statusCode: statusCode,
      isSuccess: false,
    );
  }

  factory ApiResponse.networkError(String message) {
    return ApiResponse(error: message, statusCode: 0, isSuccess: false);
  }
}
