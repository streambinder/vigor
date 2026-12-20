// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_training_complete_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostTrainingCompleteRequest _$PostTrainingCompleteRequestFromJson(
  Map<String, dynamic> json,
) => PostTrainingCompleteRequest(
  quality: json['quality'] as bool?,
  qualityReason: json['qualityReason'] as String? ?? '',
  message: json['message'] as String? ?? '',
  activityFeedback:
      (json['activityFeedback'] as Map<String, dynamic>?)?.map(
        (k, e) => MapEntry(k, e as String),
      ) ??
      {},
  activityActuals: json['activityActuals'] as Map<String, dynamic>? ?? {},
  activityReports:
      (json['activityReports'] as List<dynamic>?)
          ?.map((e) => e as String)
          .toList() ??
      [],
  completedIn: (json['completedIn'] as num?)?.toInt(),
  muscleChallenge: (json['muscleChallenge'] as Map<String, dynamic>?)?.map(
    (k, e) => MapEntry(k, (e as num).toInt()),
  ),
  jointPainMuscles: (json['jointPainMuscles'] as List<dynamic>?)
      ?.map((e) => e as String)
      .toList(),
);

Map<String, dynamic> _$PostTrainingCompleteRequestToJson(
  PostTrainingCompleteRequest instance,
) => <String, dynamic>{
  'quality': instance.quality,
  'qualityReason': instance.qualityReason,
  'message': instance.message,
  'activityFeedback': instance.activityFeedback,
  'activityActuals': instance.activityActuals,
  'activityReports': instance.activityReports,
  'completedIn': instance.completedIn,
  'muscleChallenge': instance.muscleChallenge,
  'jointPainMuscles': instance.jointPainMuscles,
};
