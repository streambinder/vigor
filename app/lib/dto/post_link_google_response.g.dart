// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_link_google_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostLinkGoogleResponse _$PostLinkGoogleResponseFromJson(
  Map<String, dynamic> json,
) => PostLinkGoogleResponse(
  status: json['status'] as String? ?? '',
  googleEmail: json['google_email'] as String?,
);

Map<String, dynamic> _$PostLinkGoogleResponseToJson(
  PostLinkGoogleResponse instance,
) => <String, dynamic>{
  'status': instance.status,
  'google_email': instance.googleEmail,
};
