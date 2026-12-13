import 'package:material_ui/material_ui.dart';

import '../language.dart';
import 'rukuno_components.dart';

String isoDate(DateTime date) => date.toIso8601String().split('T').first;

enum FieldKind { text, date, time, email, hours, minutes }

class RecordField {
  final String key;
  final String label;
  final String initial;
  final bool optional;
  final FieldKind kind;
  final Map<String, String>? choices;
  final int minLength;
  const RecordField(
    this.key,
    this.label, {
    this.initial = '',
    this.kind = FieldKind.text,
    this.optional = false,
    this.choices,
    this.minLength = 1,
  });
}

const codeField = RecordField('code', 'Code', minLength: 2);
const nameField = RecordField('name', 'Name', minLength: 2);
const dateRange = [
  RecordField('start_date', 'Start date', kind: FieldKind.date),
  RecordField('end_date', 'End date', kind: FieldKind.date),
];

Future<bool> showRecordForm(
  BuildContext context,
  String title,
  List<RecordField> fields,
  Future<dynamic> Function(Map<String, dynamic>) save, {
  String submit = 'Create',
}) async =>
    await showDialog<bool>(
      context: context,
      barrierDismissible: false,
      builder: (_) => _RecordForm(title, fields, save, submit),
    ) ??
    false;

class _RecordForm extends StatefulWidget {
  final String title;
  final List<RecordField> fields;
  final Future<dynamic> Function(Map<String, dynamic>) save;
  final String submit;
  const _RecordForm(this.title, this.fields, this.save, this.submit);
  @override
  State<_RecordForm> createState() => _RecordFormState();
}

class _RecordFormState extends State<_RecordForm> {
  final _key = GlobalKey<FormState>();
  late final _values = {
    for (final f in widget.fields)
      f.key: TextEditingController(text: f.initial),
  };
  bool _saving = false;
  String? _error;

  @override
  void dispose() {
    for (final controller in _values.values) {
      controller.dispose();
    }
    super.dispose();
  }

  Future<void> _submit() async {
    if (_saving || !_key.currentState!.validate()) return;
    setState(() {
      _saving = true;
      _error = null;
    });
    final body = <String, dynamic>{};
    for (final f in widget.fields) {
      final value = _values[f.key]!.text.trim();
      if (f.optional && value.isEmpty) continue;
      body[f.key] = switch (f.kind) {
        FieldKind.hours => double.parse(value.replaceAll(',', '.')),
        FieldKind.minutes => int.parse(value),
        _ => value,
      };
    }
    try {
      await widget.save(body);
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) {
        setState(() {
          _saving = false;
          _error = userMessage(e);
        });
      }
    }
  }

  Future<void> _pick(RecordField field) async {
    final ctrl = _values[field.key]!;
    if (field.kind == FieldKind.date) {
      final date = await showDatePicker(
        context: context,
        initialDate:
            DateTime.tryParse(ctrl.text) ??
            DateTime.tryParse(_values['start_date']?.text ?? '') ??
            DateTime.now(),
        firstDate: DateTime(1900),
        lastDate: DateTime(2200, 12, 31),
      );
      if (mounted && date != null) ctrl.text = isoDate(date);
    } else {
      final parts = ctrl.text.split(':');
      final time = await showTimePicker(
        context: context,
        initialTime: TimeOfDay(
          hour: int.parse(parts.first),
          minute: int.parse(parts.last),
        ),
      );
      if (mounted && time != null) {
        ctrl.text =
            '${time.hour.toString().padLeft(2, '0')}:${time.minute.toString().padLeft(2, '0')}';
      }
    }
  }

  String? _validate(RecordField f, String? input) {
    final value = input?.trim() ?? '';
    if (value.isEmpty) return f.optional ? null : context.tr('Required');
    if (value.length < f.minLength) {
      return context.tr('Enter at least {value} characters', f.minLength);
    }
    if (f.kind == FieldKind.email &&
        !RegExp(r'^[^\s@]+@[^\s@]+\.[^\s@]+$').hasMatch(value)) {
      return context.tr('Enter a valid email');
    }
    if (f.key == 'end_date' &&
        value.compareTo(_values['start_date']!.text) < 0) {
      return context.tr('End date must not precede start date');
    }
    if (f.kind == FieldKind.hours) {
      final hours = double.tryParse(value.replaceAll(',', '.'));
      if (hours == null || !hours.isFinite || hours <= 0) {
        return context.tr('Enter a positive duration');
      }
    }
    if (f.kind == FieldKind.minutes && (int.tryParse(value) ?? -1) < 0) {
      return context.tr('Enter a non-negative whole number');
    }
    return null;
  }

  Widget _input(RecordField field) {
    final ctrl = _values[field.key]!;
    final picker = field.kind == FieldKind.date || field.kind == FieldKind.time;
    final decoration = InputDecoration(
      labelText: field.optional
          ? '${context.tr(field.label)} (${context.tr('optional')})'
          : context.tr(field.label),
      errorMaxLines: 3,
      suffixIcon: picker
          ? Icon(
              field.kind == FieldKind.date
                  ? Icons.calendar_today_outlined
                  : Icons.schedule,
              size: 20,
            )
          : null,
    );
    if (field.choices != null) {
      return DropdownButtonFormField<String>(
        isExpanded: true,
        decoration: decoration,
        initialValue: ctrl.text.isEmpty ? null : ctrl.text,
        items: [
          for (final choice in field.choices!.entries)
            DropdownMenuItem(
              value: choice.key,
              child: Text(
                field.key == 'access_policy'
                    ? context.tr(choice.value)
                    : choice.value,
                overflow: TextOverflow.ellipsis,
              ),
            ),
        ],
        validator: (v) => _validate(field, v),
        onChanged: _saving ? null : (v) => ctrl.text = v ?? '',
      );
    }
    return TextFormField(
      controller: ctrl,
      decoration: decoration,
      enabled: !_saving,
      readOnly: picker,
      onTap: picker ? () => _pick(field) : null,
      keyboardType: switch (field.kind) {
        FieldKind.email => TextInputType.emailAddress,
        FieldKind.hours => const TextInputType.numberWithOptions(decimal: true),
        FieldKind.minutes => TextInputType.number,
        _ => TextInputType.text,
      },
      validator: (v) => _validate(field, v),
      textInputAction: field == widget.fields.last
          ? TextInputAction.done
          : TextInputAction.next,
    );
  }

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: !_saving,
    child: AlertDialog(
      scrollable: true,
      title: Text(
        context.tr(widget.title),
        style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 21),
      ),
      content: SizedBox(
        width: 420,
        child: Form(
          key: _key,
          autovalidateMode: AutovalidateMode.onUserInteractionIfError,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final field in widget.fields)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 9),
                  child: _input(field),
                ),
              if (_error != null)
                Semantics(
                  liveRegion: true,
                  child: Text(
                    context.tr(_error!),
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.error,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: _saving ? null : () => Navigator.pop(context),
          child: Text(context.tr('Cancel')),
        ),
        FilledButton(
          onPressed: _saving ? null : _submit,
          child: Text(
            _saving ? context.tr('Saving...') : context.tr(widget.submit),
          ),
        ),
      ],
    ),
  );
}
