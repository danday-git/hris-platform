import 'dart:async';
import 'dart:convert';
import 'package:http/http.dart' as http;

class ApiException implements Exception {
  final int statusCode;
  final String code;
  final String message;

  ApiException(this.statusCode, this.code, this.message);

  @override
  String toString() => '[$statusCode] $code: $message';
}

class AuthSession {
  String accessToken;
  String refreshToken;
  final String userId;
  final String tenantId;
  final String fullName;
  final String email;
  final List<String> permissions;
  String? companyId;

  AuthSession({
    required this.accessToken,
    required this.refreshToken,
    required this.userId,
    required this.tenantId,
    required this.fullName,
    required this.email,
    required this.permissions,
    this.companyId,
  });

  bool hasPermission(String perm) =>
      permissions.contains('*') || permissions.contains(perm);
}

class RukunoApiClient {
  final String baseUrl;
  final http.Client _http;
  AuthSession? session;

  RukunoApiClient({
    this.baseUrl = const String.fromEnvironment(
      'RUKUNO_API_URL',
      defaultValue: 'http://localhost:8080',
    ),
    http.Client? httpClient,
  }) : _http = httpClient ?? http.Client();

  Map<String, String> _headers({bool withAuth = true}) {
    final h = <String, String>{'Content-Type': 'application/json'};
    if (withAuth && session != null) {
      h['Authorization'] = 'Bearer ${session!.accessToken}';
      if (session!.companyId != null && session!.companyId!.isNotEmpty) {
        h['X-Company-ID'] = session!.companyId!;
      }
    }
    return h;
  }

  Future<dynamic> request(
    String method,
    String path, {
    Map<String, dynamic>? body,
    bool withAuth = true,
    bool retryOn401 = true,
  }) async {
    final uri = Uri.parse('$baseUrl$path');
    final encoded = body != null ? jsonEncode(body) : null;
    http.Response res;
    switch (method.toUpperCase()) {
      case 'GET':
        res = await _http.get(uri, headers: _headers(withAuth: withAuth));
        break;
      case 'POST':
        res = await _http.post(uri, headers: _headers(withAuth: withAuth), body: encoded);
        break;
      case 'PUT':
        res = await _http.put(uri, headers: _headers(withAuth: withAuth), body: encoded);
        break;
      case 'PATCH':
        res = await _http.patch(uri, headers: _headers(withAuth: withAuth), body: encoded);
        break;
      case 'DELETE':
        res = await _http.delete(uri, headers: _headers(withAuth: withAuth));
        break;
      default:
        throw ArgumentError('Unsupported HTTP method: $method');
    }

    if (res.statusCode == 401 && withAuth && retryOn401 && session != null && session!.refreshToken.isNotEmpty) {
      final refreshed = await _tryRefresh();
      if (refreshed) {
        return request(method, path, body: body, withAuth: withAuth, retryOn401: false);
      }
    }

    Map<String, dynamic> decoded = {};
    if (res.body.isNotEmpty) {
      final parsed = jsonDecode(res.body);
      if (parsed is Map<String, dynamic>) decoded = parsed;
    }

    if (res.statusCode < 200 || res.statusCode >= 300) {
      final err = decoded['error'] is Map<String, dynamic>
          ? decoded['error'] as Map<String, dynamic>
          : <String, dynamic>{};
      throw ApiException(
        res.statusCode,
        (err['code'] ?? 'HTTP_ERROR').toString(),
        (err['message'] ?? res.reasonPhrase ?? 'Request failed').toString(),
      );
    }
    return decoded['data'];
  }

  Future<bool> _tryRefresh() async {
    if (session == null) return false;
    try {
      final data = await request(
        'POST',
        '/api/v1/auth/refresh',
        body: {'refresh_token': session!.refreshToken},
        withAuth: false,
        retryOn401: false,
      );
      if (data is Map<String, dynamic> && data['access_token'] != null) {
        session!.accessToken = data['access_token'].toString();
        if (data['refresh_token'] != null) {
          session!.refreshToken = data['refresh_token'].toString();
        }
        return true;
      }
    } catch (_) {}
    return false;
  }

  Future<AuthSession> login({
    required String tenantSlug,
    required String email,
    required String password,
    String? companyId,
  }) async {
    final data = await request(
      'POST',
      '/api/v1/auth/login',
      body: {'tenant_slug': tenantSlug, 'email': email, 'password': password},
      withAuth: false,
    ) as Map<String, dynamic>;

    final user = (data['user'] as Map<String, dynamic>?) ?? <String, dynamic>{};
    final perms = ((data['permissions'] as List<dynamic>?) ??
            (user['permissions'] as List<dynamic>?) ??
            const ['*'])
        .map((e) => e.toString())
        .toList();

    session = AuthSession(
      accessToken: (data['access_token'] ?? '').toString(),
      refreshToken: (data['refresh_token'] ?? '').toString(),
      userId: (user['id'] ?? '').toString(),
      tenantId: (user['tenant_id'] ?? '').toString(),
      fullName: (user['full_name'] ?? email).toString(),
      email: (user['email'] ?? email).toString(),
      permissions: perms,
      companyId: companyId ?? (user['default_company_id']?.toString()),
    );
    return session!;
  }

  Future<void> logout() async {
    try {
      if (session != null) {
        await request('POST', '/api/v1/auth/logout', body: {'refresh_token': session!.refreshToken});
      }
    } finally {
      session = null;
    }
  }

  // Domain API wrappers connected directly to Go /api/v1
  Future<Map<String, dynamic>> getAnalyticsOverview() async =>
      ((await request('GET', '/api/v1/reports/overview')) as Map<String, dynamic>?) ?? {};

  Future<List<dynamic>> listCompanies() async =>
      ((await request('GET', '/api/v1/companies')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listEmployees({String query = '', int page = 1}) async {
    final q = query.isNotEmpty ? '&q=${Uri.encodeQueryComponent(query)}' : '';
    return ((await request('GET', '/api/v1/employees?page=$page&limit=20$q')) as List<dynamic>?) ?? [];
  }

  Future<List<dynamic>> listAttendance() async =>
      ((await request('GET', '/api/v1/attendance')) as List<dynamic>?) ?? [];

  Future<dynamic> checkIn({String source = 'ess_app'}) =>
      request('POST', '/api/v1/attendance/check-in', body: {'source': source});

  Future<dynamic> checkOut({String source = 'ess_app'}) =>
      request('POST', '/api/v1/attendance/check-out', body: {'source': source});

  Future<List<dynamic>> listLeaveApplications() async =>
      ((await request('GET', '/api/v1/leave/applications')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listLeaveBalances() async =>
      ((await request('GET', '/api/v1/leave/balances')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listApprovalInbox() async =>
      ((await request('GET', '/api/v1/approvals/inbox')) as List<dynamic>?) ?? [];

  Future<dynamic> approveTask(String id, {String comment = 'Approved'}) =>
      request('POST', '/api/v1/approvals/$id/approve', body: {'comment': comment});

  Future<dynamic> rejectTask(String id, {String comment = 'Rejected'}) =>
      request('POST', '/api/v1/approvals/$id/reject', body: {'comment': comment});

  Future<List<dynamic>> listPayrollRuns() async =>
      ((await request('GET', '/api/v1/payroll/runs')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listSalarySlips() async =>
      ((await request('GET', '/api/v1/payroll/slips')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listJobOpenings() async =>
      ((await request('GET', '/api/v1/recruitment/openings')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listExpenseClaims() async =>
      ((await request('GET', '/api/v1/expenses/claims')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listTrainingPrograms() async =>
      ((await request('GET', '/api/v1/training/programs')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listNotifications() async =>
      ((await request('GET', '/api/v1/notifications')) as List<dynamic>?) ?? [];

  Future<dynamic> markNotificationRead(String id) =>
      request('POST', '/api/v1/notifications/$id/read');
}
