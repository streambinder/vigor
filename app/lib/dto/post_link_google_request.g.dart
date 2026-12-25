// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'post_link_google_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PostLinkGoogleRequest _$PostLinkGoogleRequestFromJson(
  Map<String, dynamic> json,
) => PostLinkGoogleRequest(
  iDToken: json['id_token'] as String? ?? '',
  confirmDifferent: json['confirm_different'] as bool,
);

Map<String, dynamic> _$PostLinkGoogleRequestToJson(
  PostLinkGoogleRequest instance,
) => <String, dynamic>{
  'id_token': instance.iDToken,
  'confirm_different': instance.confirmDifferent,
};
