// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_activity_alternative_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostActivityAlternativeResponse _$PostActivityAlternativeResponseFromJson(
  Map<String, dynamic> json,
) => PostActivityAlternativeResponse(
  exercise: ExerciseCatalogItem.fromJson(
    json['exercise'] as Map<String, dynamic>,
  ),
  reps: (json['reps'] as num?)?.toInt(),
  duration: (json['duration'] as num?)?.toInt(),
  rest: (json['rest'] as num?)?.toInt(),
  weightKg: (json['weight_kg'] as num?)?.toDouble(),
);

Map<String, dynamic> _$PostActivityAlternativeResponseToJson(
  PostActivityAlternativeResponse instance,
) => <String, dynamic>{
  'exercise': instance.exercise.toJson(),
  'reps': instance.reps,
  'duration': instance.duration,
  'rest': instance.rest,
  'weight_kg': instance.weightKg,
};
