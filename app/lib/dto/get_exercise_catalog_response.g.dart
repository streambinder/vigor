// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'get_exercise_catalog_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

GetExerciseCatalogResponse _$GetExerciseCatalogResponseFromJson(
  Map<String, dynamic> json,
) => GetExerciseCatalogResponse(
  exercises:
      (json['exercises'] as List<dynamic>?)
          ?.map((e) => ExerciseCatalogItem.fromJson(e as Map<String, dynamic>))
          .toList() ??
      [],
);

Map<String, dynamic> _$GetExerciseCatalogResponseToJson(
  GetExerciseCatalogResponse instance,
) => <String, dynamic>{
  'exercises': instance.exercises.map((e) => e.toJson()).toList(),
};
