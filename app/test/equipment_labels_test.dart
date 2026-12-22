import 'dart:ui';

import 'package:flutter_test/flutter_test.dart';
import 'package:vigor/generated/app_localizations.dart';
import 'package:vigor/models/equipment_info.dart';
import 'package:vigor/utils/knowledge_labels.dart';

// Cycle 029: equipment labels come from the catalog data names,
// grouped dedicated machines included; the hardcoded switch stays
// only as the offline and modifier fallback.
void main() {
  test('equipment info parses names, parent and traits', () {
    final item = EquipmentInfo.fromJson({
      'id': 'alpha machine',
      'is_weighted': false,
      'aliases': ['alpha'],
      'names': {'en': 'Alpha Machine', 'it': 'Macchina Alfa'},
      'parent': 'generic machine',
      'dedicated': true,
      'loadable': true,
    });
    expect(item.parent, 'generic machine');
    expect(item.dedicated, isTrue);
    expect(item.loadable, isTrue);
    expect(item.labelFor('it'), 'Macchina Alfa');
    expect(item.labelFor('fr'), 'Alpha Machine');
  });

  test('label reads registered catalog names before the switch', () async {
    KnowledgeLabels.registerEquipment([
      const EquipmentInfo(
        id: 'alpha machine',
        isWeighted: false,
        names: {'en': 'Alpha Machine', 'it': 'Macchina Alfa'},
        parent: 'generic machine',
        dedicated: true,
        loadable: true,
      ),
    ]);
    final italian = await AppLocalizations.delegate.load(const Locale('it'));
    expect(
      KnowledgeLabels.equipmentLabel('alpha machine', italian),
      'Macchina Alfa',
    );
    final english = await AppLocalizations.delegate.load(const Locale('en'));
    expect(
      KnowledgeLabels.equipmentLabel('alpha machine', english),
      'Alpha Machine',
    );
    // Unregistered ids keep the fallback behavior.
    expect(KnowledgeLabels.equipmentLabel('barbell', english), isNotEmpty);
  });
}
