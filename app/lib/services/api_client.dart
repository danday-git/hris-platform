import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:http/http.dart' as http;
import 'package:shared_preferences/shared_preferences.dart';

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
  final List<String>? companyPermissions;
  String? companyId;
  String? employeeId;
  final List<String> companyIds;

  AuthSession({
    required this.accessToken,
    required this.refreshToken,
    required this.userId,
    required this.tenantId,
    required this.fullName,
    required this.email,
    required this.permissions,
    this.companyPermissions,
    this.companyId,
    this.employeeId,
    this.companyIds = const [],
  });

  bool hasPermission(String perm) =>
      permissions.contains('*') || permissions.contains(perm);

  bool companyCan(String perm) =>
      companyPermissions?.contains(perm) ?? hasPermission(perm);

  Map<String, dynamic> toJson() => {
    'access_token': accessToken,
    'refresh_token': refreshToken,
    'user_id': userId,
    'tenant_id': tenantId,
    'full_name': fullName,
    'email': email,
    'permissions': permissions,
    'company_permissions': companyPermissions,
    'company_id': companyId,
    'employee_id': employeeId,
    'company_ids': companyIds,
  };

  factory AuthSession.fromJson(Map<String, dynamic> j) => AuthSession(
    accessToken: (j['access_token'] ?? '').toString(),
    refreshToken: (j['refresh_token'] ?? '').toString(),
    userId: (j['user_id'] ?? '').toString(),
    tenantId: (j['tenant_id'] ?? '').toString(),
    fullName: (j['full_name'] ?? '').toString(),
    email: (j['email'] ?? '').toString(),
    companyPermissions: (j['company_permissions'] as List?)?.cast<String>(),
    permissions: ((j['permissions'] as List<dynamic>?) ?? const [])
        .map((e) => e.toString())
        .toList(),
    companyId: j['company_id']?.toString(),
    employeeId: j['employee_id']?.toString(),
    companyIds: ((j['company_ids'] as List<dynamic>?) ?? const [])
        .map((e) => e.toString())
        .toList(),
  );
}

class RukunoApiClient {
  static const _storageKey = 'rukuno_auth_session_v1';

  final String baseUrl;
  final http.Client _http;
  final bool enablePersistence;
  AuthSession? session;
  Future<bool>? _refreshing;
  bool get _cookie =>
      kIsWeb &&
      (baseUrl.isEmpty || Uri.parse(baseUrl).origin == Uri.base.origin);

  RukunoApiClient({
    this.baseUrl = const String.fromEnvironment(
      'RUKUNO_API_URL',
      defaultValue: 'http://localhost:8080',
    ),
    http.Client? httpClient,
    this.enablePersistence = true,
  }) : _http = httpClient ?? http.Client();

  Future<void> saveSession() async {
    if (!enablePersistence) return;
    try {
      final prefs = await SharedPreferences.getInstance();
      if (session == null) {
        await prefs.remove(_storageKey);
      } else if (kIsWeb) {
        await prefs.remove(_storageKey);
        if (_cookie) {
          await prefs.setString(
            _storageKey,
            jsonEncode({'company_id': session!.companyId}),
          );
        }
      } else {
        await prefs.setString(_storageKey, jsonEncode(session!.toJson()));
      }
    } catch (_) {
      // Ignore storage errors in headless test environments.
    }
  }

  Future<bool> restoreSession() async {
    if (!enablePersistence) return session != null;
    try {
      final prefs = await SharedPreferences.getInstance();
      final raw = prefs.getString(_storageKey);
      if (raw == null || raw.isEmpty) return false;
      final parsed = jsonDecode(raw);
      if (parsed is Map<String, dynamic>) {
        final restored = AuthSession.fromJson(parsed);
        if (kIsWeb) {
          await prefs.remove(_storageKey);
          if (!_cookie || restored.accessToken.isNotEmpty) return false;
          session = restored;
          if (!await _tryRefresh()) {
            session = null;
            return false;
          }
          await loadProfile(restored.companyId);
          return true;
        }
        if (restored.accessToken.isNotEmpty) {
          session = restored;
          try {
            await loadProfile(restored.companyId);
          } on ApiException catch (e) {
            if (e.statusCode == 401 || e.statusCode == 403) {
              session = null;
              await saveSession();
              return false;
            }
          }
          return true;
        }
      }
    } catch (_) {
      session = null;
    }
    return false;
  }

  Map<String, String> _headers({bool withAuth = true}) {
    final h = <String, String>{'Content-Type': 'application/json'};
    if (_cookie) h['X-Rukuno-Web'] = '1';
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
    String? companyScope,
    Uint8List? file,
    bool download = false,
  }) async {
    final uri = Uri.parse('$baseUrl$path');
    final current = session;
    final headers = _headers(withAuth: withAuth);
    if (withAuth && companyScope != null) {
      headers['X-Company-ID'] = companyScope;
    }
    final encoded = body != null ? jsonEncode(body) : null;
    http.Response res;
    switch (method.toUpperCase()) {
      case 'GET':
        res = await _http.get(uri, headers: headers);
        break;
      case 'POST':
        if (file == null) {
          res = await _http.post(uri, headers: headers, body: encoded);
        } else {
          final upload = http.MultipartRequest('POST', uri)
            ..headers.addAll(headers..remove('Content-Type'))
            ..fields.addAll(body!.cast<String, String>())
            ..files.add(
              http.MultipartFile.fromBytes('file', file, filename: 'document'),
            );
          res = await http.Response.fromStream(await _http.send(upload));
        }
        break;
      case 'PUT':
        res = await _http.put(uri, headers: headers, body: encoded);
        break;
      case 'PATCH':
        res = await _http.patch(uri, headers: headers, body: encoded);
        break;
      case 'DELETE':
        res = await _http.delete(uri, headers: headers);
        break;
      default:
        throw ArgumentError('Unsupported HTTP method: $method');
    }

    if (res.statusCode == 401 &&
        withAuth &&
        retryOn401 &&
        current != null &&
        current == session &&
        (_cookie || current.refreshToken.isNotEmpty)) {
      final refreshed =
          headers['Authorization'] != 'Bearer ${current.accessToken}' ||
          await (_refreshing ??= _tryRefresh().whenComplete(
            () => _refreshing = null,
          ));
      if (refreshed && current == session) {
        return request(
          method,
          path,
          body: body,
          withAuth: withAuth,
          retryOn401: false,
          companyScope: companyScope,
          file: file,
          download: download,
        );
      }
    }

    if (download && res.statusCode == 200) return res.bodyBytes;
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
    final current = session;
    if (session == null) return false;
    try {
      final data = await request(
        'POST',
        '/api/v1/auth/refresh',
        body: {'refresh_token': session!.refreshToken},
        withAuth: false,
        retryOn401: false,
      );
      if (current == session &&
          data is Map<String, dynamic> &&
          data['access_token'] != null) {
        session!.accessToken = data['access_token'].toString();
        if (data['refresh_token'] != null) {
          session!.refreshToken = data['refresh_token'].toString();
        }
        await saveSession();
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

    final accessToken = (data['access_token'] ?? '').toString();
    final refreshToken = (data['refresh_token'] ?? '').toString();

    final embeddedUser = (data['user'] as Map<String, dynamic>?);
    if (embeddedUser != null) {
      final perms =
          ((data['permissions'] as List<dynamic>?) ??
                  (embeddedUser['permissions'] as List<dynamic>?) ??
                  const [])
              .map((e) => e.toString())
              .toList();
      session = AuthSession(
        accessToken: accessToken,
        refreshToken: refreshToken,
        userId: (embeddedUser['id'] ?? '').toString(),
        tenantId: (embeddedUser['tenant_id'] ?? '').toString(),
        fullName: (embeddedUser['full_name'] ?? email).toString(),
        email: (embeddedUser['email'] ?? email).toString(),
        permissions: perms,
        companyId: companyId ?? embeddedUser['default_company_id']?.toString(),
        employeeId: embeddedUser['employee_id']?.toString(),
      );
      await saveSession();
      return session!;
    }

    // Standard Go backend flow: /auth/login returns TokenPair, then /auth/me returns identity, permissions, employee, and company_ids.
    session = AuthSession(
      accessToken: accessToken,
      refreshToken: refreshToken,
      userId: '',
      tenantId: '',
      fullName: email,
      email: email,
      permissions: const [],
      companyId: companyId,
    );

    try {
      return await loadProfile(companyId);
    } catch (_) {
      session = null;
      rethrow;
    }
  }

  Future<AuthSession> loadProfile(String? companyId) async {
    final current = session!;
    final me = await request(
      'GET',
      '/api/v1/auth/me',
      companyScope: companyId,
    ) as Map<String, dynamic>;
    if (session != current) throw StateError('Session changed');
    final emp = me['employee'] as Map<String, dynamic>?;
    final cids = ((me['company_ids'] as List<dynamic>?) ?? const [])
        .map((e) => e.toString())
        .toList();
    final perms = ((me['permissions'] as List<dynamic>?) ?? const [])
        .map((e) => e.toString())
        .toList();

    final linked = emp?['company_id']?.toString();
    // Initial identity lookup only includes tenant-wide permissions.
    if (companyId == null && cids.isNotEmpty) {
      return loadProfile(cids.contains(linked) ? linked : cids.first);
    }

    session = AuthSession(
      accessToken: current.accessToken,
      refreshToken: current.refreshToken,
      userId: (me['id'] ?? '').toString(),
      tenantId: (me['tenant_id'] ?? '').toString(),
      fullName: (me['full_name'] ?? current.email).toString(),
      email: (me['email'] ?? current.email).toString(),
      permissions: perms,
      companyId: companyId,
      companyPermissions: (me['company_permissions'] as List?)?.cast<String>(),
      employeeId: linked == companyId ? (emp?['id']?.toString()) : null,
      companyIds: cids,
    );
    await saveSession();
    return session!;
  }

  Future<void> logout() async {
    try {
      if (session != null) {
        await request(
          'POST',
          '/api/v1/auth/logout',
          body: {'refresh_token': session!.refreshToken},
        );
      }
    } catch (_) {
      // Clear local session even if server token already expired.
    } finally {
      session = null;
      await saveSession();
    }
  }

  // --- Organization ---
  Future<List<dynamic>> listCompanies() async =>
      ((await request('GET', '/api/v1/companies')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listBranches() async =>
      ((await request('GET', '/api/v1/branches')) as List<dynamic>?) ?? [];

  Future<dynamic> createBranch(Map<String, dynamic> body) =>
      request('POST', '/api/v1/branches', body: body);

  Future<List<dynamic>> listDepartments() async =>
      ((await request('GET', '/api/v1/departments')) as List<dynamic>?) ?? [];

  Future<dynamic> createDepartment(Map<String, dynamic> body) =>
      request('POST', '/api/v1/departments', body: body);

  Future<List<dynamic>> listDesignations() async =>
      ((await request('GET', '/api/v1/designations')) as List<dynamic>?) ?? [];

  Future<dynamic> createDesignation(Map<String, dynamic> body) =>
      request('POST', '/api/v1/designations', body: body);

  Future<List<dynamic>> listWorkLocations() async =>
      ((await request('GET', '/api/v1/work-locations')) as List<dynamic>?) ??
      [];

  // --- Employees ---
  Future<List<dynamic>> listEmployees({
    String query = '',
    int page = 1,
    String? status,
  }) async {
    final q = query.isNotEmpty
        ? '&search=${Uri.encodeQueryComponent(query)}'
        : '';
    final filter = status == null
        ? ''
        : '&status=${Uri.encodeQueryComponent(status)}';
    return ((await request(
          'GET',
          '/api/v1/employees?page=$page&per_page=20$q$filter',
        )) as List<dynamic>?) ??
        [];
  }

  Future<dynamic> createEmployee(Map<String, dynamic> body) =>
      request('POST', '/api/v1/employees', body: body);

  Future<Map<String, dynamic>> getEmployeeHistory(String id) async =>
      await request('GET', '/api/v1/employees/$id/history')
          as Map<String, dynamic>;

  Future<dynamic> updateEmployee(String id, Map<String, dynamic> body) =>
      request('PUT', '/api/v1/employees/$id', body: body);

  // --- Attendance & Shifts ---
  Future<List<dynamic>> listAttendance({
    String? employeeId,
    String? from,
    String? to,
  }) async {
    final path = Uri(
      path: '/api/v1/attendance',
      queryParameters: {
        'employee_id': ?employeeId,
        'from_date': ?from,
        'to_date': ?to,
      },
    );
    return ((await request('GET', path.toString())) as List<dynamic>?) ?? [];
  }

  Future<dynamic> checkIn({String source = 'web', String? employeeId}) {
    final empId = employeeId ?? session?.employeeId;
    final payload = <String, dynamic>{'source': source};
    if (empId != null && empId.isNotEmpty) payload['employee_id'] = empId;
    return request('POST', '/api/v1/attendance/check-in', body: payload);
  }

  Future<dynamic> checkOut({String source = 'web', String? employeeId}) {
    final empId = employeeId ?? session?.employeeId;
    final payload = <String, dynamic>{'source': source};
    if (empId != null && empId.isNotEmpty) payload['employee_id'] = empId;
    return request('POST', '/api/v1/attendance/check-out', body: payload);
  }

  Future<List<dynamic>> listShifts() async =>
      ((await request('GET', '/api/v1/shifts')) as List<dynamic>?) ?? [];

  Future<dynamic> createShift(Map<String, dynamic> body) =>
      request('POST', '/api/v1/shifts', body: body);

  // --- Leave ---
  Future<List<dynamic>> listLeaveTypes() async =>
      ((await request('GET', '/api/v1/leave/types')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listLeaveApplications() async =>
      ((await request('GET', '/api/v1/leave/applications'))
          as List<dynamic>?) ??
      [];

  Future<List<dynamic>> listLeaveBalances() async =>
      ((await request('GET', '/api/v1/leave/balances')) as List<dynamic>?) ??
      [];

  Future<dynamic> createLeaveApplication(Map<String, dynamic> body) =>
      request('POST', '/api/v1/leave/applications', body: body);

  Future<dynamic> approveLeaveApplication(String id) =>
      request('POST', '/api/v1/leave/applications/$id/approve', body: {});

  Future<dynamic> submitLeaveApplication(String id) =>
      request('POST', '/api/v1/leave/applications/$id/submit', body: {});

  Future<dynamic> cancelLeaveApplication(String id) =>
      request('POST', '/api/v1/leave/applications/$id/cancel', body: {});

  // --- Workflow & Approvals ---
  Future<List<dynamic>> listWorkflows() async =>
      ((await request('GET', '/api/v1/workflows')) as List<dynamic>?) ?? [];

  Future<List<dynamic>> listApprovalInbox() async =>
      ((await request('GET', '/api/v1/approvals/inbox')) as List<dynamic>?) ??
      [];

  Future<dynamic> approveTask(String id, {String comment = 'Approved'}) =>
      request(
        'POST',
        '/api/v1/approvals/$id/approve',
        body: {'comment': comment},
      );

  Future<dynamic> rejectTask(String id, {String comment = 'Rejected'}) =>
      request(
        'POST',
        '/api/v1/approvals/$id/reject',
        body: {'comment': comment},
      );

  // --- Payroll ---
  Future<List<dynamic>> listPayrollPeriods() async =>
      ((await request('GET', '/api/v1/payroll/periods')) as List<dynamic>?) ??
      [];

  Future<dynamic> createPayrollPeriod(Map<String, dynamic> body) =>
      request('POST', '/api/v1/payroll/periods', body: body);

  Future<List<dynamic>> listPayrollRuns() async =>
      ((await request('GET', '/api/v1/payroll/runs')) as List<dynamic>?) ?? [];

  Future<dynamic> createPayrollRun(Map<String, dynamic> body) =>
      request('POST', '/api/v1/payroll/runs', body: body);

  Future<dynamic> calculatePayrollRun(String id) =>
      request('POST', '/api/v1/payroll/runs/$id/calculate', body: {});

  Future<dynamic> submitPayrollRun(String id) =>
      request('POST', '/api/v1/payroll/runs/$id/submit', body: {});

  Future<dynamic> approvePayrollRun(String id) =>
      request('POST', '/api/v1/payroll/runs/$id/approve', body: {});

  Future<dynamic> finalizePayrollRun(String id) =>
      request('POST', '/api/v1/payroll/runs/$id/finalize', body: {});

  Future<List<dynamic>> listSalarySlips() async =>
      ((await request('GET', '/api/v1/payroll/slips')) as List<dynamic>?) ?? [];

  // --- Advanced HR: Recruitment, Performance, Expense, Documents, Training, Reports ---
  Future<List<dynamic>> listJobOpenings() async =>
      ((await request('GET', '/api/v1/recruitment/openings'))
          as List<dynamic>?) ??
      [];

  Future<dynamic> createJobOpening(Map<String, dynamic> body) =>
      request('POST', '/api/v1/recruitment/openings', body: body);

  Future<List<dynamic>> listJobApplicants() async =>
      ((await request('GET', '/api/v1/recruitment/applicants'))
          as List<dynamic>?) ??
      [];

  Future<List<dynamic>> listPerformanceCycles() async =>
      ((await request('GET', '/api/v1/performance/cycles'))
          as List<dynamic>?) ??
      [];

  Future<dynamic> createPerformanceCycle(Map<String, dynamic> body) =>
      request('POST', '/api/v1/performance/cycles', body: body);

  Future<List<dynamic>> listExpenseCategories() async =>
      ((await request('GET', '/api/v1/expenses/categories'))
          as List<dynamic>?) ??
      [];

  Future<List<dynamic>> listExpenseClaims() async =>
      ((await request('GET', '/api/v1/expenses/claims')) as List<dynamic>?) ??
      [];

  Future<dynamic> createExpenseClaim(Map<String, dynamic> body) =>
      request('POST', '/api/v1/expenses/claims', body: body);

  Future<dynamic> submitExpenseClaim(String id) =>
      request('POST', '/api/v1/expenses/claims/$id/submit', body: {});

  Future<dynamic> approveExpenseClaim(String id) =>
      request('POST', '/api/v1/expenses/claims/$id/approve', body: {});

  Future<dynamic> reimburseExpenseClaim(String id) =>
      request('POST', '/api/v1/expenses/claims/$id/reimburse', body: {});

  Future<List<dynamic>> listDocumentCategories() async =>
      ((await request('GET', '/api/v1/documents/categories'))
          as List<dynamic>?) ??
      [];

  Future<dynamic> createDocumentCategory(Map<String, dynamic> body) =>
      request('POST', '/api/v1/documents/categories', body: body);

  Future<List<dynamic>> listExpiringDocuments({int days = 90}) async =>
      ((await request('GET', '/api/v1/documents/expiring?days=$days'))
          as List<dynamic>?) ??
      [];

  Future<List<dynamic>> listTrainingPrograms() async =>
      ((await request('GET', '/api/v1/training/programs')) as List<dynamic>?) ??
      [];

  Future<dynamic> createTrainingProgram(Map<String, dynamic> body) =>
      request('POST', '/api/v1/training/programs', body: body);

  Future<Map<String, dynamic>> getAnalyticsOverview() async =>
      ((await request('GET', '/api/v1/reports/overview'))
          as Map<String, dynamic>?) ??
      {};

  // --- Notifications ---
  Future<List<dynamic>> listNotifications() async =>
      ((await request('GET', '/api/v1/notifications')) as List<dynamic>?) ?? [];

  Future<dynamic> markNotificationRead(String id) =>
      request('POST', '/api/v1/notifications/$id/read');
}
