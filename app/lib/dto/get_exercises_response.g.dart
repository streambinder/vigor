// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'get_exercises_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GetExercisesResponse _$GetExercisesResponseFromJson(
  Map<String, dynamic> json,
) => GetExercisesResponse(
  exercises:
      (json['exercises'] as List<dynamic>?)
          ?.map((e) => ExerciseCatalogItem.fromJson(e as Map<String, dynamic>))
          .toList() ??
      [],
);

Map<String, dynamic> _$GetExercisesResponseToJson(
  GetExercisesResponse instance,
) => <String, dynamic>{
  'exercises': instance.exercises.map((e) => e.toJson()).toList(),
};
