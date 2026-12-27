// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'shared_plan.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SharedPlan _$SharedPlanFromJson(Map<String, dynamic> json) => SharedPlan(
  name: json['name'] as String? ?? '',
  days:
      (json['days'] as List<dynamic>?)
          ?.map((e) => PlanDay.fromJson(e as Map<String, dynamic>))
          .toList() ??
      [],
  exercises:
      (json['exercises'] as List<dynamic>?)
          ?.map((e) => ExerciseCatalogItem.fromJson(e as Map<String, dynamic>))
          .toList() ??
      [],
);

Map<String, dynamic> _$SharedPlanToJson(SharedPlan instance) =>
    <String, dynamic>{
      'name': instance.name,
      'days': instance.days.map((e) => e.toJson()).toList(),
      'exercises': instance.exercises.map((e) => e.toJson()).toList(),
    };
