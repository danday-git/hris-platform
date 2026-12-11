import 'dart:convert';
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:http/http.dart' as http;

class ApiClient {
  ApiClient({String? baseUrl}) : baseUrl = baseUrl ?? _defaultBaseUrl();

  static String _defaultBaseUrl() {
    const defined = String.fromEnvironment('API_BASE_URL');
    if (defined.isNotEmpty) return defined;
    if (kIsWeb) return '${Uri.base.origin}/api/v1';
    return 'http://localhost:8080/api/v1';
  }

  final String baseUrl;
  String? _accessToken;
  Map<String, dynamic>? currentUser;

  bool get isAuthenticated => _accessToken != null;

  bool get isAdmin {
    final roles = (currentUser?['roles'] as List<dynamic>?) ?? const [];
    return roles.contains('hr_admin') || roles.contains('super_admin');
  }

  Map<String, String> get _headers => {
        'Content-Type': 'application/json',
        if (_accessToken != null) 'Authorization': 'Bearer $_accessToken',
      };

  Future<Map<String, dynamic>> login(String email, String password) async {
    final res = await http.post(
      Uri.parse('$baseUrl/auth/login'),
      headers: {'Content-Type': 'application/json'},
      body: jsonEncode({'email': email, 'password': password}),
    );
    final body = _decode(res);
    _accessToken = body['access_token'] as String;
    currentUser = body['user'] as Map<String, dynamic>;
    return body;
  }

  void logout() {
    _accessToken = null;
    currentUser = null;
  }

  Future<Map<String, dynamic>> getDashboardSummary() async =>
      Map<String, dynamic>.from(await _get('/dashboard/summary'));

  Future<Map<String, dynamic>> getAttendanceToday() async =>
      Map<String, dynamic>.from(await _get('/attendance/today'));

  Future<Map<String, dynamic>> checkIn() async =>
      Map<String, dynamic>.from(await _post('/attendance/check-in', {}));

  Future<Map<String, dynamic>> checkOut() async =>
      Map<String, dynamic>.from(await _post('/attendance/check-out', {}));

  Future<Map<String, dynamic>> toggleOnboardingTask(String id) async =>
      Map<String, dynamic>.from(await _patch('/onboarding/tasks/$id/toggle', {}));

  Future<List<dynamic>> getEmployees() async => List<dynamic>.from(await _get('/employees'));

  Future<void> createEmployee(Map<String, dynamic> payload) async =>
      await _post('/employees', payload);

  Future<List<dynamic>> getDevices() async => List<dynamic>.from(await _get('/devices'));

  Future<List<dynamic>> getOpenings() async =>
      List<dynamic>.from(await _get('/recruitment/openings'));

  Future<List<dynamic>> getApplicants() async =>
      List<dynamic>.from(await _get('/recruitment/applicants'));

  Future<void> updateApplicantStage(String id, String stage) async =>
      await _patch('/recruitment/applicants/$id/stage', {'stage': stage});

  Future<List<dynamic>> getLeaveTypes() async =>
      List<dynamic>.from(await _get('/leave-types'));

  Future<List<dynamic>> getLeaveBalances() async =>
      List<dynamic>.from(await _get('/leave-balances'));

  Future<List<dynamic>> getLeaveApplications() async =>
      List<dynamic>.from(await _get('/leave-applications'));

  Future<void> createLeaveApplication(Map<String, dynamic> payload) async =>
      await _post('/leave-applications', payload);

  Future<void> approveLeave(String id) async =>
      await _post('/leave-applications/$id/approve', {});

  Future<void> rejectLeave(String id) async =>
      await _post('/leave-applications/$id/reject', {});

  Future<Map<String, dynamic>> processPayroll({bool includeThr = false}) async =>
      Map<String, dynamic>.from(
        await _post('/payroll/process', {'include_thr': includeThr}),
      );

  Future<List<dynamic>> getSalarySlips() async =>
      List<dynamic>.from(await _get('/payroll/slips'));

  Future<List<dynamic>> getPerformanceReviews() async =>
      List<dynamic>.from(await _get('/performance/reviews'));

  Future<List<dynamic>> getExpenses() async =>
      List<dynamic>.from(await _get('/expenses'));

  Future<dynamic> _get(String path) async {
    final res = await http.get(Uri.parse('$baseUrl$path'), headers: _headers);
    return _decode(res);
  }

  Future<dynamic> _post(String path, Map<String, dynamic> payload) async {
    final res = await http.post(
      Uri.parse('$baseUrl$path'),
      headers: _headers,
      body: jsonEncode(payload),
    );
    return _decode(res);
  }

  Future<dynamic> _patch(String path, Map<String, dynamic> payload) async {
    final res = await http.patch(
      Uri.parse('$baseUrl$path'),
      headers: _headers,
      body: jsonEncode(payload),
    );
    return _decode(res);
  }

  dynamic _decode(http.Response res) {
    final map = jsonDecode(res.body) as Map<String, dynamic>;
    if (res.statusCode >= 400 || map['error'] != null) {
      final err = map['error'] as Map<String, dynamic>?;
      throw Exception(err?['message'] ?? 'Request failed (${res.statusCode})');
    }
    return map['data'];
  }
}
